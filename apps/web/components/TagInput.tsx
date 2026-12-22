"use client";

import { useId, useState } from "react";

// Mirrors the API's tag validation: 1-32 chars, a-z/0-9/-/_ and must start
// with a letter or digit.
const MAX_TAG_LENGTH = 32;
const TAG_RE = /^[a-z0-9][a-z0-9_-]{0,31}$/;

const INVALID_TAG_MESSAGE =
  "Tags use 1-32 characters: a-z, 0-9, - and _, starting with a letter or digit.";

const TOO_LONG_TAG_MESSAGE = `Tags can be at most ${MAX_TAG_LENGTH} characters long.`;

function duplicateTagMessage(tag: string): string {
  return `"${tag}" is already a tag on this contract.`;
}

/**
 * Why a proposed tag is refused, using the same rules as the API, or null when
 * it can be added. Expects a trimmed, lower-cased tag.
 */
function tagRejectionReason(tag: string, tags: string[]): string | null {
  if (tag.length > MAX_TAG_LENGTH) return TOO_LONG_TAG_MESSAGE;
  if (!TAG_RE.test(tag)) return INVALID_TAG_MESSAGE;
  if (tags.includes(tag)) return duplicateTagMessage(tag);
  return null;
}

interface TagInputProps {
  /** Current tags for the contract. */
  tags: string[];
  /** Called with a normalized, valid, not-yet-present tag. */
  onAdd: (tag: string) => void;
  /** Called with a tag to remove. */
  onRemove: (tag: string) => void;
  /** Disables editing (e.g. while a request is in flight). */
  disabled?: boolean;
  /** Server-side error to surface under the input. */
  error?: string | null;
  placeholder?: string;
}

/**
 * A lightweight chip input for contract tags. Type a tag and press Enter (or
 * comma) to add it; press the × on a chip (or Backspace on an empty input) to
 * remove it. Purely presentational: the parent owns the tag list and performs
 * the API calls.
 */
export function TagInput({
  tags,
  onAdd,
  onRemove,
  disabled = false,
  error = null,
  placeholder = "Add a tag…",
}: TagInputProps) {
  const [value, setValue] = useState("");
  const [inputError, setInputError] = useState<string | null>(null);
  const messageId = useId();

  const commit = () => {
    const tag = value.trim().toLowerCase();
    if (!tag) return;
    // A refused tag stays in the input, with focus, so it can be corrected.
    // Duplicates are refused here too rather than bounced off the API.
    const reason = tagRejectionReason(tag, tags);
    if (reason) {
      setInputError(reason);
      return;
    }
    setInputError(null);
    setValue("");
    onAdd(tag);
  };

  const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "Enter" || e.key === ",") {
      e.preventDefault();
      commit();
    } else if (e.key === "Backspace" && value === "" && tags.length > 0) {
      onRemove(tags[tags.length - 1]);
    }
  };

  const message = inputError ?? error;

  return (
    <div>
      <div className="flex flex-wrap items-center gap-1.5">
        {tags.map((tag) => (
          <span
            key={tag}
            data-testid="tag-chip"
            className="inline-flex items-center gap-1 rounded-full bg-[var(--color-accent)]/15 px-2.5 py-0.5 text-xs font-medium text-[var(--color-accent)]"
          >
            {tag}
            <button
              type="button"
              aria-label={`Remove tag ${tag}`}
              disabled={disabled}
              onClick={() => onRemove(tag)}
              className="rounded-full leading-none opacity-70 transition-opacity hover:opacity-100 disabled:cursor-not-allowed"
            >
              ×
            </button>
          </span>
        ))}
        <input
          id="tag-input"
          data-testid="tag-input"
          type="text"
          value={value}
          disabled={disabled}
          onChange={(e) => {
            setValue(e.target.value);
            setInputError(null);
          }}
          onKeyDown={handleKeyDown}
          placeholder={placeholder}
          aria-label="Add tag"
          aria-invalid={inputError ? true : undefined}
          aria-describedby={message ? messageId : undefined}
          autoComplete="off"
          spellCheck={false}
          className="min-w-[8rem] flex-1 rounded-lg border border-[var(--color-border)] bg-[var(--color-bg)] px-3 py-1.5 text-sm text-[var(--color-text-primary)] placeholder-[var(--color-text-secondary)] focus:border-[var(--color-accent)] focus:outline-none"
        />
      </div>
      {message && (
        <p
          id={messageId}
          role="alert"
          data-testid="tag-input-message"
          className="mt-1.5 text-xs text-[var(--color-danger-text)]"
        >
          {message}
        </p>
      )}
    </div>
  );
}
