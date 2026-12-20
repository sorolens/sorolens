package xyz.sorolens.sdk;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertThrows;

import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.time.ZoneOffset;
import org.junit.jupiter.api.Test;

class RetryPolicyClockTest {

    /** Wed, 21 Oct 2015 07:28:00 GMT, the RFC 9110 example date. */
    private static final Clock FIXED =
            Clock.fixed(Instant.parse("2015-10-21T07:28:00Z"), ZoneOffset.UTC);

    @Test
    void futureDateHasAnExactDelay() {
        assertEquals(Duration.ofSeconds(90),
                RetryPolicy.parseRetryAfter("Wed, 21 Oct 2015 07:29:30 GMT", FIXED));
        assertEquals(Duration.ofSeconds(1),
                RetryPolicy.parseRetryAfter("Wed, 21 Oct 2015 07:28:01 GMT", FIXED));
    }

    @Test
    void dateEqualToTheClockReturnsZero() {
        assertEquals(Duration.ZERO,
                RetryPolicy.parseRetryAfter("Wed, 21 Oct 2015 07:28:00 GMT", FIXED));
    }

    @Test
    void pastDateReturnsZero() {
        assertEquals(Duration.ZERO,
                RetryPolicy.parseRetryAfter("Wed, 21 Oct 2015 07:27:59 GMT", FIXED));
        assertEquals(Duration.ZERO,
                RetryPolicy.parseRetryAfter("Thu, 01 Jan 1970 00:00:00 GMT", FIXED));
    }

    @Test
    void malformedInputKeepsTheNullFallback() {
        assertNull(RetryPolicy.parseRetryAfter("nonsense", FIXED));
        assertNull(RetryPolicy.parseRetryAfter("Wed, 32 Oct 2015 07:28:00 GMT", FIXED));
        assertNull(RetryPolicy.parseRetryAfter("1.5", FIXED));
        assertNull(RetryPolicy.parseRetryAfter("", FIXED));
        assertNull(RetryPolicy.parseRetryAfter(null, FIXED));
    }

    @Test
    void numericDelaysIgnoreTheClock() {
        assertEquals(Duration.ofSeconds(12), RetryPolicy.parseRetryAfter(" 12 ", FIXED));
        assertEquals(Duration.ZERO, RetryPolicy.parseRetryAfter("-5", FIXED));
    }

    @Test
    void publicParserStillUsesTheWallClock() {
        assertEquals(Duration.ZERO, RetryPolicy.parseRetryAfter("Thu, 01 Jan 1970 00:00:00 GMT"));
        assertNull(RetryPolicy.parseRetryAfter("nonsense"));
    }

    @Test
    void nullClockIsRejected() {
        assertThrows(NullPointerException.class, () -> RetryPolicy.parseRetryAfter("12", null));
    }
}
