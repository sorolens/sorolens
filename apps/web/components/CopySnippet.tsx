"use client";

/**
 * A short, copyable command or request snippet with a visible copy action.
 *
 * The snippet itself is a <pre><code> so screen readers get the exact text;
 * the copy button reports success through a status region rather than changing
 * focus.
 */

import { useEffect, useId, useRef, useState } from "react";

interface CopySnippetProps {
  /** Text placed in the clipboard, without line-number decoration. */
  code: string;
  /** What is being copied, used in the button's accessible name. */
  label: string;
  /** Language shown as a small caption, e.g. "bash". */
  language?: string;
}

export function CopySnippet({ code, label, language }: CopySnippetProps) {
  const [copied, setCopied] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [fallback, setFallback] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const fallbackText = useRef<HTMLTextAreaElement | null>(null);
  const fallbackId = useId();

  useEffect(
    () => () => {
      if (timer.current) clearTimeout(timer.current);
    },
    []
  );

  async function copy() {
    setError(null);
    try {
      if (!navigator.clipboard?.writeText) {
        throw new Error("clipboard API unavailable");
      }
      await navigator.clipboard.writeText(code);
      setCopied(true);
      setFallback(false);
      if (timer.current) clearTimeout(timer.current);
      timer.current = setTimeout(() => setCopied(false), 2000);
    } catch {
      setError("Could not copy to the clipboard.");
      setFallback(true);
    }
  }

  return (
    <div className="rounded-lg border border-[var(--color-border)] bg-[var(--color-bg-card)]">
      <div className="flex items-center justify-between gap-3 border-b border-[var(--color-border)] px-3 py-2">
        <span className="font-mono text-xs uppercase tracking-wide text-[var(--color-text-secondary)]">
          {language ?? "shell"}
        </span>
        <button
          type="button"
          onClick={() => void copy()}
          className="rounded-md border border-[var(--color-border)] px-2.5 py-1 text-xs font-medium text-[var(--color-text-primary)] transition-colors hover:border-[var(--color-accent)]"
        >
          {copied ? "Copied" : `Copy ${label}`}
        </button>
      </div>
      <pre className="overflow-x-auto px-3 py-3 text-left text-xs leading-relaxed">
        <code className="font-mono text-[var(--color-text-primary)]">
          {code}
        </code>
      </pre>
      <span aria-live="polite" className="sr-only">
        {copied ? `${label} copied to the clipboard.` : ""}
      </span>
      {error && (
        <p
          role="alert"
          className="px-3 pb-2 text-xs text-[var(--color-danger-text)]"
        >
          {error}
        </p>
      )}
      {fallback && (
        <div className="border-t border-[var(--color-border)] px-3 py-3">
          <label
            htmlFor={fallbackId}
            className="text-xs text-[var(--color-text-secondary)]"
          >
            Select the text below and copy it manually.
          </label>
          <textarea
            id={fallbackId}
            ref={fallbackText}
            readOnly
            value={code}
            rows={Math.min(Math.max(code.split("\n").length, 2), 10)}
            className="mt-1 w-full resize-y rounded-md border border-[var(--color-border)] bg-[var(--color-bg-page)] px-2 py-1.5 font-mono text-xs text-[var(--color-text-primary)]"
          />
          <button
            type="button"
            onClick={() => {
              fallbackText.current?.focus();
              fallbackText.current?.select();
            }}
            className="mt-2 rounded-md border border-[var(--color-border)] px-2.5 py-1 text-xs font-medium text-[var(--color-text-primary)] transition-colors hover:border-[var(--color-accent)]"
          >
            Select all
          </button>
        </div>
      )}
    </div>
  );
}
