package handler

import (
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sorolens/sorolens/apps/api/internal/store"
)

func sampleReport() store.MonthlySLA {
	first := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	last := time.Date(2026, 2, 28, 23, 0, 0, 0, time.UTC)
	return store.MonthlySLA{
		ContractID:           "CABCDEFGHIJKLMNOPQRSTUVWXYZ234567ABCDEFGHIJKLMNOPQRSTUVWX",
		Month:                "2026-02",
		UptimePct:            99.95,
		TotalChecks:          2000,
		HealthyChecks:        1999,
		Incidents:            1,
		MTTRSeconds:          300,
		TotalDowntimeSeconds: 300,
		LongestOutageSeconds: 300,
		CriticalAlerts:       0,
		WarningAlerts:        2,
		InfoAlerts:           1,
		TotalAlerts:          3,
		FirstCheck:           &first,
		LastCheck:            &last,
	}
}

func TestSignReportIsStableAndKeyDependent(t *testing.T) {
	payload := []byte("uptime_pct=99.9500\n")

	a := signReport([]byte("key-one"), payload)
	b := signReport([]byte("key-one"), payload)
	if a != b {
		t.Fatalf("signature is not deterministic: %s vs %s", a, b)
	}
	if len(a) != 64 {
		t.Fatalf("HMAC-SHA256 hex signature should be 64 chars, got %d", len(a))
	}
	if c := signReport([]byte("key-two"), payload); c == a {
		t.Fatal("different keys produced the same signature")
	}
	if d := signReport([]byte("key-one"), []byte("uptime_pct=1.0000\n")); d == a {
		t.Fatal("different payloads produced the same signature")
	}
	if e := signReport(nil, payload); e != "" {
		t.Fatalf("no key should mean no signature, got %q", e)
	}
}

func TestRenderReportTextIsCanonical(t *testing.T) {
	rep := sampleReport()
	got := renderReportText(rep)

	// The signature covers this exact rendering, so it must be stable.
	for _, want := range []string{
		"contract_id=" + rep.ContractID,
		"month=2026-02",
		"uptime_pct=99.9500",
		"mttr_seconds=300.00",
		"total_checks=2000",
		"ongoing_outage=false",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("canonical text missing %q\n%s", want, got)
		}
	}
}

func TestRenderReportCSVRoundTrips(t *testing.T) {
	body, err := renderReportCSV(sampleReport())
	if err != nil {
		t.Fatalf("renderReportCSV: %v", err)
	}

	records, err := csv.NewReader(bytes.NewReader(body)).ReadAll()
	if err != nil {
		t.Fatalf("output is not valid CSV: %v", err)
	}
	if len(records) < 2 {
		t.Fatalf("expected a header and rows, got %d records", len(records))
	}
	if records[0][0] != "metric" || records[0][1] != "value" {
		t.Fatalf("unexpected header: %v", records[0])
	}

	values := make(map[string]string, len(records))
	for _, r := range records[1:] {
		if len(r) != 2 {
			t.Fatalf("row is not metric,value: %v", r)
		}
		values[r[0]] = r[1]
	}
	for k, want := range map[string]string{
		"month":           "2026-02",
		"uptime_pct":      "99.9500",
		"incidents":       "1",
		"mttr_seconds":    "300.00",
		"ongoing_outage":  "false",
		"critical_alerts": "0",
	} {
		if values[k] != want {
			t.Fatalf("csv[%s] = %q, want %q", k, values[k], want)
		}
	}
}

func TestRenderReportCSVEscapesContractIDThatLooksNumeric(t *testing.T) {
	rep := sampleReport()
	rep.ContractID = "0123456789"
	body, err := renderReportCSV(rep)
	if err != nil {
		t.Fatalf("renderReportCSV: %v", err)
	}
	records, err := csv.NewReader(bytes.NewReader(body)).ReadAll()
	if err != nil {
		t.Fatalf("not valid CSV: %v", err)
	}
	for _, r := range records[1:] {
		if r[0] == "contract_id" && r[1] != "0123456789" {
			t.Fatalf("contract_id round-trip = %q", r[1])
		}
	}
}

func TestRenderReportPDFHasValidStructure(t *testing.T) {
	body, err := renderReportPDF(sampleReport(), strings.Repeat("deadbeef", 8))
	if err != nil {
		t.Fatalf("renderReportPDF: %v", err)
	}

	if !bytes.HasPrefix(body, []byte("%PDF-1.4")) {
		t.Fatal("missing PDF header")
	}
	if !bytes.HasSuffix(body, []byte("%%EOF\n")) {
		t.Fatal("missing EOF trailer")
	}
	if !bytes.Contains(body, []byte("xref")) || !bytes.Contains(body, []byte("startxref")) {
		t.Fatal("missing cross-reference table")
	}
	if !bytes.Contains(body, []byte("/Type /Catalog")) {
		t.Fatal("missing catalog")
	}
	if !bytes.Contains(body, []byte("deadbeef")) {
		t.Fatal("signature was not embedded in the document")
	}
	if !bytes.Contains(body, []byte("/Keywords")) {
		t.Fatal("signature was not placed in the Info dictionary")
	}

	// The whole file hinges on the xref offsets being byte-exact, so verify
	// each one actually points at its object header.
	lines := strings.Split(string(body), "\n")
	xrefStart := -1
	for i, l := range lines {
		if l == "xref" {
			xrefStart = i
			break
		}
	}
	if xrefStart < 0 {
		t.Fatal("no xref keyword")
	}
	header := strings.Fields(lines[xrefStart+1]) // "0 N"
	if len(header) != 2 {
		t.Fatalf("malformed xref header: %q", lines[xrefStart+1])
	}
	count, err := strconv.Atoi(header[1])
	if err != nil {
		t.Fatalf("malformed xref count: %v", err)
	}

	// First entry (object 0) is the free-list head.
	for objNum := 1; objNum < count; objNum++ {
		entry := lines[xrefStart+2+objNum]
		if len(entry) < 18 {
			t.Fatalf("xref entry %d too short: %q", objNum, entry)
		}
		off, err := strconv.Atoi(strings.TrimSpace(entry[:10]))
		if err != nil {
			t.Fatalf("xref entry %d offset unparseable: %q", objNum, entry)
		}
		want := fmt.Sprintf("%d 0 obj", objNum)
		if off < 0 || off >= len(body) {
			t.Fatalf("object %d offset %d out of range", objNum, off)
		}
		if !strings.HasPrefix(string(body[off:]), want) {
			t.Fatalf("xref offset for object %d does not point at %q", objNum, want)
		}
	}
}

func TestRenderReportPDFPaginatesLongContent(t *testing.T) {
	var doc pdfDoc
	lines := make([]string, pdfLinesPerPage+5)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", i)
	}
	doc.AddLines(lines)

	if len(doc.pages) != 2 {
		t.Fatalf("got %d pages, want 2 for %d lines", len(doc.pages), len(lines))
	}
	if len(doc.pages[0]) != pdfLinesPerPage {
		t.Fatalf("first page has %d lines, want %d", len(doc.pages[0]), pdfLinesPerPage)
	}
	if !bytes.Contains(doc.Bytes(), []byte("Page 2 of 2")) {
		t.Fatal("expected a page-number footer")
	}
}

func TestEscapePDFTextNeutralisesDelimiters(t *testing.T) {
	got := escapePDFText(`a(b)c\d`)
	want := `a\(b\)c\\d`
	if got != want {
		t.Fatalf("escapePDFText = %q, want %q", got, want)
	}
}

func TestRenderSLABadgeColourThresholds(t *testing.T) {
	cases := []struct {
		name    string
		uptime  float64
		data    bool
		wantHex string
		wantTxt string
	}{
		{"met", 99.95, true, "#2ea44f", "99.950%"},
		{"at risk", 99.30, true, "#d29922", "99.300%"},
		{"missed", 95.00, true, "#d73a49", "95.000%"},
		{"no data", 0, false, "#9ca3af", "no data"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rep := store.MonthlySLA{Month: "2026-02", UptimePct: tc.uptime}
			if tc.data {
				rep.TotalChecks = 10
			}
			svg := renderSLABadge(rep)

			if !strings.HasPrefix(svg, "<svg") || !strings.HasSuffix(svg, "</svg>") {
				t.Fatalf("not an SVG document: %s", svg)
			}
			if !strings.Contains(svg, tc.wantHex) {
				t.Fatalf("expected colour %s for %v%%:\n%s", tc.wantHex, tc.uptime, svg)
			}
			if !strings.Contains(svg, tc.wantTxt) {
				t.Fatalf("expected text %q:\n%s", tc.wantTxt, svg)
			}
			if !strings.Contains(svg, "SLA 2026-02") {
				t.Fatal("missing label")
			}
		})
	}
}

func TestRenderSLABadgeIsWellFormedXML(t *testing.T) {
	svg := renderSLABadge(sampleReport())
	// Parse it as real XML: the previous hand-rolled tag counter treated any
	// opening tag carrying attributes as self-closing and so rejected a valid
	// document.
	dec := xml.NewDecoder(strings.NewReader(svg))
	for {
		if _, err := dec.Token(); err != nil {
			if err == io.EOF {
				break
			}
			t.Fatalf("badge is not well-formed XML: %v\n%s", err, svg)
		}
	}
}

func TestReportFilenameIsSanitised(t *testing.T) {
	got := reportFilename("CABCDEFGHIJKLMNOPQRSTUVWXYZ234567", "2026-02", "pdf")
	if got != "sorolens-sla-CABCDEFGHIJ-2026-02.pdf" {
		t.Fatalf("filename = %q", got)
	}
}

func TestBadgeCacheControlCapsCurrentMonth(t *testing.T) {
	current := store.CurrentMonth(time.Now())
	if v := badgeCacheControl(current); !strings.Contains(v, "max-age=300") {
		t.Fatalf("current month should have a short TTL, got %q", v)
	}
	if v := badgeCacheControl("2020-01"); !strings.Contains(v, "max-age=86400") {
		t.Fatalf("a closed month should cache longer, got %q", v)
	}
}

func TestFormatSeconds(t *testing.T) {
	for _, tc := range []struct {
		in   float64
		want string
	}{
		{0, "0s"},
		{-5, "0s"},
		{45, "45s"},
		{300, "5.0m"},
		{7200, "2.0h"},
	} {
		if got := formatSeconds(tc.in); got != tc.want {
			t.Fatalf("formatSeconds(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSLAVerdict(t *testing.T) {
	var noData store.MonthlySLA
	if got := slaVerdict(noData); !strings.Contains(got, "no data") {
		t.Fatalf("verdict = %q", got)
	}
	ongoing := store.MonthlySLA{TotalChecks: 10, UptimePct: 50, OngoingOutage: true}
	if got := slaVerdict(ongoing); !strings.Contains(got, "DEGRADED") {
		t.Fatalf("verdict = %q", got)
	}
}

// Guard against the canonical text ever growing a field that is not covered by
// the signature, which would silently make the signature cover less than the
// report contains.
func TestCanonicalTextCoversEveryMetric(t *testing.T) {
	text := renderReportText(sampleReport())
	for _, key := range []string{
		"contract_id", "month", "uptime_pct", "total_checks", "healthy_checks",
		"incidents", "mttr_seconds", "total_downtime_seconds",
		"longest_outage_seconds", "ongoing_outage", "critical_alerts",
		"warning_alerts", "info_alerts", "total_alerts", "first_check", "last_check",
	} {
		matched, err := regexp.MatchString(`(?m)^`+key+`=`, text)
		if err != nil {
			t.Fatalf("bad pattern: %v", err)
		}
		if !matched {
			t.Fatalf("canonical text is missing %q, so it is not signed:\n%s", key, text)
		}
	}
}

func assertMonthlySLAMatches(t *testing.T, label string, got, want store.MonthlySLA) {
	t.Helper()
	if got.ContractID != want.ContractID || got.Month != want.Month {
		t.Fatalf("%s: identity = (%q, %q), want (%q, %q)", label, got.ContractID, got.Month, want.ContractID, want.Month)
	}
	if got.TotalChecks != want.TotalChecks || got.HealthyChecks != want.HealthyChecks || got.UptimePct != want.UptimePct {
		t.Fatalf("%s: checks/uptime = (%d/%d, %v%%), want (%d/%d, %v%%)",
			label, got.HealthyChecks, got.TotalChecks, got.UptimePct, want.HealthyChecks, want.TotalChecks, want.UptimePct)
	}
	if got.Incidents != want.Incidents || got.OngoingOutage != want.OngoingOutage ||
		got.MTTRSeconds != want.MTTRSeconds || got.TotalDowntimeSeconds != want.TotalDowntimeSeconds ||
		got.LongestOutageSeconds != want.LongestOutageSeconds {
		t.Fatalf("%s: incidents = %+v, want %+v", label, got, want)
	}
	if got.TotalAlerts != want.TotalAlerts || got.CriticalAlerts != want.CriticalAlerts ||
		got.WarningAlerts != want.WarningAlerts || got.InfoAlerts != want.InfoAlerts {
		t.Fatalf("%s: alerts = (%d: %d/%d/%d), want (%d: %d/%d/%d)",
			label, got.TotalAlerts, got.CriticalAlerts, got.WarningAlerts, got.InfoAlerts,
			want.TotalAlerts, want.CriticalAlerts, want.WarningAlerts, want.InfoAlerts)
	}
	if (got.FirstCheck == nil) != (want.FirstCheck == nil) || (got.FirstCheck != nil && !got.FirstCheck.Equal(*want.FirstCheck)) {
		t.Fatalf("%s: first_check = %v, want %v", label, got.FirstCheck, want.FirstCheck)
	}
	if (got.LastCheck == nil) != (want.LastCheck == nil) || (got.LastCheck != nil && !got.LastCheck.Equal(*want.LastCheck)) {
		t.Fatalf("%s: last_check = %v, want %v", label, got.LastCheck, want.LastCheck)
	}
}

func TestMonthlySLABoundaries_LeapYearAndUTCOffsets(t *testing.T) {
	const contractID = "CLEAPYEAR2024CONTRACT000000000000000000000000000000000001"

	// Verify leap-year February 2024 spans [2024-02-01T00:00:00Z, 2024-03-01T00:00:00Z).
	febFrom, febTo, err := store.MonthRange("2024-02")
	if err != nil {
		t.Fatalf("MonthRange(2024-02): %v", err)
	}
	if got := febTo.Sub(febFrom); got != 29*24*time.Hour {
		t.Fatalf("2024-02 duration = %v, want 29 days", got)
	}
	if got := febTo.Format(time.RFC3339); got != "2024-03-01T00:00:00Z" {
		t.Fatalf("2024-02 upper bound = %s, want 2024-03-01T00:00:00Z", got)
	}

	utcPlus5 := time.FixedZone("UTC+5", 5*3600)
	utcMinus5 := time.FixedZone("UTC-5", -5*3600)
	utcPlus9 := time.FixedZone("UTC+9", 9*3600)

	// Fixed February and March 2024 dataset including leap day (2024-02-29),
	// the last nanosecond before the month boundary, and an exact boundary check
	// at 2024-03-01T00:00:00Z.
	tFeb01 := time.Date(2024, time.February, 1, 0, 0, 0, 0, time.UTC)                // exact Feb start
	tFeb29Outage := time.Date(2024, time.February, 29, 20, 0, 0, 0, time.UTC)        // leap day incident start
	tFeb29Recover := time.Date(2024, time.February, 29, 22, 30, 0, 0, time.UTC)      // local 2024-03-01 in +05:00
	tFeb29End := time.Date(2024, time.February, 29, 23, 59, 59, 999999999, time.UTC) // last instant of Feb 29
	tMar01Boundary := time.Date(2024, time.March, 1, 0, 0, 0, 0, time.UTC)           // exact Feb/Mar boundary; local Feb 29 in -05:00
	tMar01Early := time.Date(2024, time.March, 1, 2, 0, 0, 0, time.UTC)              // local Feb 29 in -05:00
	tMar15 := time.Date(2024, time.March, 15, 12, 0, 0, 0, time.UTC)

	utcChecks := []store.HealthCheck{
		{ContractID: contractID, Status: "Healthy", Timestamp: tFeb01},
		{ContractID: contractID, Status: "Degraded", Timestamp: tFeb29Outage},
		{ContractID: contractID, Status: "Healthy", Timestamp: tFeb29Recover},
		{ContractID: contractID, Status: "Healthy", Timestamp: tFeb29End},
		{ContractID: contractID, Status: "Degraded", Timestamp: tMar01Boundary},
		{ContractID: contractID, Status: "Healthy", Timestamp: tMar01Early},
		{ContractID: contractID, Status: "Healthy", Timestamp: tMar15},
	}
	offsetChecks := []store.HealthCheck{
		{ContractID: contractID, Status: "Healthy", Timestamp: tFeb01.In(utcMinus5)},          // 2024-01-31T19:00:00-05:00
		{ContractID: contractID, Status: "Degraded", Timestamp: tFeb29Outage.In(utcPlus9)},    // 2024-03-01T05:00:00+09:00
		{ContractID: contractID, Status: "Healthy", Timestamp: tFeb29Recover.In(utcPlus5)},    // 2024-03-01T03:30:00+05:00
		{ContractID: contractID, Status: "Healthy", Timestamp: tFeb29End.In(utcPlus5)},        // 2024-03-01T04:59:59.999999999+05:00
		{ContractID: contractID, Status: "Degraded", Timestamp: tMar01Boundary.In(utcMinus5)}, // 2024-02-29T19:00:00-05:00
		{ContractID: contractID, Status: "Healthy", Timestamp: tMar01Early.In(utcMinus5)},     // 2024-02-29T21:00:00-05:00
		{ContractID: contractID, Status: "Healthy", Timestamp: tMar15.In(utcPlus9)},
	}

	utcAlerts := []store.ContractAlert{
		{ContractID: contractID, Severity: "Warning", Timestamp: tFeb29Outage},
		{ContractID: contractID, Severity: "Info", Timestamp: tFeb29End},
		{ContractID: contractID, Severity: "Critical", Timestamp: tMar01Boundary},
	}
	offsetAlerts := []store.ContractAlert{
		{ContractID: contractID, Severity: "Warning", Timestamp: tFeb29Outage.In(utcPlus9)},
		{ContractID: contractID, Severity: "Info", Timestamp: tFeb29End.In(utcPlus5)},
		{ContractID: contractID, Severity: "Critical", Timestamp: tMar01Boundary.In(utcMinus5)},
	}

	febUTC := store.ComputeMonthlySLA(contractID, "2024-02", utcChecks, utcAlerts)
	marUTC := store.ComputeMonthlySLA(contractID, "2024-03", utcChecks, utcAlerts)
	febOffset := store.ComputeMonthlySLA(contractID, "2024-02", offsetChecks, offsetAlerts)
	marOffset := store.ComputeMonthlySLA(contractID, "2024-03", offsetChecks, offsetAlerts)

	// Assert expected independent February counts directly.
	if febUTC.TotalChecks != 4 || febUTC.HealthyChecks != 3 || febUTC.UptimePct != 75 {
		t.Fatalf("2024-02 checks/uptime = (%d/%d, %v%%), want (3/4, 75%%)",
			febUTC.HealthyChecks, febUTC.TotalChecks, febUTC.UptimePct)
	}
	if febUTC.Incidents != 1 || febUTC.OngoingOutage || febUTC.MTTRSeconds != 9000 {
		t.Fatalf("2024-02 incidents = (count=%d, ongoing=%t, mttr=%v), want (1, false, 9000)",
			febUTC.Incidents, febUTC.OngoingOutage, febUTC.MTTRSeconds)
	}
	if febUTC.TotalAlerts != 2 || febUTC.WarningAlerts != 1 || febUTC.InfoAlerts != 1 || febUTC.CriticalAlerts != 0 {
		t.Fatalf("2024-02 alerts = %+v, want total=2 (0 crit, 1 warn, 1 info)", febUTC)
	}
	if febUTC.FirstCheck == nil || !febUTC.FirstCheck.Equal(tFeb01) || febUTC.LastCheck == nil || !febUTC.LastCheck.Equal(tFeb29End) {
		t.Fatalf("2024-02 bounds = (%v, %v), want (%v, %v)", febUTC.FirstCheck, febUTC.LastCheck, tFeb01, tFeb29End)
	}

	// Assert expected independent March counts directly.
	if marUTC.TotalChecks != 3 || marUTC.HealthyChecks != 2 {
		t.Fatalf("2024-03 checks = %d/%d, want 2/3", marUTC.HealthyChecks, marUTC.TotalChecks)
	}
	if marUTC.Incidents != 1 || marUTC.OngoingOutage || marUTC.MTTRSeconds != 7200 {
		t.Fatalf("2024-03 incidents = (count=%d, ongoing=%t, mttr=%v), want (1, false, 7200)",
			marUTC.Incidents, marUTC.OngoingOutage, marUTC.MTTRSeconds)
	}
	if marUTC.TotalAlerts != 1 || marUTC.CriticalAlerts != 1 || marUTC.WarningAlerts != 0 || marUTC.InfoAlerts != 0 {
		t.Fatalf("2024-03 alerts = %+v, want total=1 (1 crit, 0 warn, 0 info)", marUTC)
	}
	if marUTC.FirstCheck == nil || !marUTC.FirstCheck.Equal(tMar01Boundary) || marUTC.LastCheck == nil || !marUTC.LastCheck.Equal(tMar15) {
		t.Fatalf("2024-03 bounds = (%v, %v), want (%v, %v)", marUTC.FirstCheck, marUTC.LastCheck, tMar01Boundary, tMar15)
	}

	// Adjacent months must neither lose nor double-count any observation.
	if febUTC.TotalChecks+marUTC.TotalChecks != int64(len(utcChecks)) {
		t.Fatalf("check sum across Feb+Mar = %d, want %d", febUTC.TotalChecks+marUTC.TotalChecks, len(utcChecks))
	}
	if febUTC.TotalAlerts+marUTC.TotalAlerts != int64(len(utcAlerts)) {
		t.Fatalf("alert sum across Feb+Mar = %d, want %d", febUTC.TotalAlerts+marUTC.TotalAlerts, len(utcAlerts))
	}

	// Mixed-offset dataset must match the UTC dataset and render identically.
	assertMonthlySLAMatches(t, "2024-02 offset vs UTC", febOffset, febUTC)
	assertMonthlySLAMatches(t, "2024-03 offset vs UTC", marOffset, marUTC)
	if renderReportText(febOffset) != renderReportText(febUTC) {
		t.Fatalf("2024-02 canonical text differed across offsets:\nUTC:\n%s\noffset:\n%s",
			renderReportText(febUTC), renderReportText(febOffset))
	}
	if renderReportText(marOffset) != renderReportText(marUTC) {
		t.Fatalf("2024-03 canonical text differed across offsets:\nUTC:\n%s\noffset:\n%s",
			renderReportText(marUTC), renderReportText(marOffset))
	}

	// Report history must match standalone monthly computations for both UTC and
	// non-UTC `now` timestamps (including March 31 to guard against AddDate drift).
	nowUTC := time.Date(2024, time.March, 31, 23, 0, 0, 0, time.UTC)
	nowOffset := time.Date(2024, time.March, 1, 0, 30, 0, 0, time.UTC).In(utcMinus5) // 2024-02-29T19:30:00-05:00 -> still 2024-03 in UTC
	for name, tc := range map[string]struct {
		now    time.Time
		checks []store.HealthCheck
		alerts []store.ContractAlert
	}{
		"utc_history":    {now: nowUTC, checks: utcChecks, alerts: utcAlerts},
		"offset_history": {now: nowOffset, checks: offsetChecks, alerts: offsetAlerts},
	} {
		hist := store.ComputeMonthlySLAHistory(contractID, 2, tc.now, tc.checks, tc.alerts)
		if len(hist) != 2 {
			t.Fatalf("%s: got %d buckets, want 2", name, len(hist))
		}
		assertMonthlySLAMatches(t, name+"[0] vs standalone 2024-02", hist[0], febUTC)
		assertMonthlySLAMatches(t, name+"[1] vs standalone 2024-03", hist[1], marUTC)
	}
}

func TestMonthlySLABoundaries_SameInstantAcrossOffsetsLandsInSameMonth(t *testing.T) {
	const contractID = "COFFSETEQUIVALENCE00000000000000000000000000000000000001"
	utcPlus5 := time.FixedZone("UTC+5", 5*3600)
	utcMinus5 := time.FixedZone("UTC-5", -5*3600)

	cases := []struct {
		name          string
		instantA      time.Time
		instantB      time.Time
		expectedMonth string
		adjacentMonth string
	}{
		{
			name:          "feb_start_boundary_utc_vs_minus5",
			instantA:      time.Date(2024, time.February, 1, 0, 0, 0, 0, time.UTC),
			instantB:      time.Date(2024, time.February, 1, 0, 0, 0, 0, time.UTC).In(utcMinus5), // 2024-01-31T19:00:00-05:00
			expectedMonth: "2024-02",
			adjacentMonth: "2024-01",
		},
		{
			name:          "leap_day_late_evening_utc_vs_plus5",
			instantA:      time.Date(2024, time.February, 29, 22, 30, 0, 0, time.UTC),
			instantB:      time.Date(2024, time.February, 29, 22, 30, 0, 0, time.UTC).In(utcPlus5), // 2024-03-01T03:30:00+05:00
			expectedMonth: "2024-02",
			adjacentMonth: "2024-03",
		},
		{
			name:          "leap_day_final_instant_utc_vs_plus5",
			instantA:      time.Date(2024, time.February, 29, 23, 59, 59, 999999999, time.UTC),
			instantB:      time.Date(2024, time.February, 29, 23, 59, 59, 999999999, time.UTC).In(utcPlus5),
			expectedMonth: "2024-02",
			adjacentMonth: "2024-03",
		},
		{
			name:          "march_start_exact_boundary_utc_vs_minus5",
			instantA:      time.Date(2024, time.March, 1, 0, 0, 0, 0, time.UTC),
			instantB:      time.Date(2024, time.March, 1, 0, 0, 0, 0, time.UTC).In(utcMinus5), // 2024-02-29T19:00:00-05:00
			expectedMonth: "2024-03",
			adjacentMonth: "2024-02",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !tc.instantA.Equal(tc.instantB) {
				t.Fatalf("fixture error: %v != %v", tc.instantA, tc.instantB)
			}

			for label, ts := range map[string]time.Time{"offsetA": tc.instantA, "offsetB": tc.instantB} {
				checks := []store.HealthCheck{{ContractID: contractID, Status: "Healthy", Timestamp: ts}}
				alerts := []store.ContractAlert{{ContractID: contractID, Severity: "Warning", Timestamp: ts}}

				inExpected := store.ComputeMonthlySLA(contractID, tc.expectedMonth, checks, alerts)
				inAdjacent := store.ComputeMonthlySLA(contractID, tc.adjacentMonth, checks, alerts)

				if inExpected.TotalChecks != 1 || inExpected.TotalAlerts != 1 {
					t.Fatalf("%s (%s): expected month %s got checks=%d alerts=%d, want 1/1",
						label, ts.Format(time.RFC3339Nano), tc.expectedMonth, inExpected.TotalChecks, inExpected.TotalAlerts)
				}
				if inAdjacent.TotalChecks != 0 || inAdjacent.TotalAlerts != 0 {
					t.Fatalf("%s (%s): adjacent month %s got checks=%d alerts=%d, want 0/0",
						label, ts.Format(time.RFC3339Nano), tc.adjacentMonth, inAdjacent.TotalChecks, inAdjacent.TotalAlerts)
				}
			}
		})
	}
}
