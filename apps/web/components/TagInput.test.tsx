import * as matchers from "@testing-library/jest-dom/matchers";
import { cleanup, render, screen, fireEvent } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { TagInput } from "./TagInput";

expect.extend(matchers);

describe("TagInput", () => {
  afterEach(cleanup);

  it("adds a normalized tag on Enter", () => {
    const onAdd = vi.fn();
    render(<TagInput tags={[]} onAdd={onAdd} onRemove={vi.fn()} />);

    const input = screen.getByTestId("tag-input");
    fireEvent.change(input, { target: { value: "  Prod  " } });
    fireEvent.keyDown(input, { key: "Enter" });

    expect(onAdd).toHaveBeenCalledWith("prod");
    expect((input as HTMLInputElement).value).toBe("");
  });

  it("adds a tag on comma", () => {
    const onAdd = vi.fn();
    render(<TagInput tags={[]} onAdd={onAdd} onRemove={vi.fn()} />);

    const input = screen.getByTestId("tag-input");
    fireEvent.change(input, { target: { value: "defi" } });
    fireEvent.keyDown(input, { key: "," });

    expect(onAdd).toHaveBeenCalledWith("defi");
  });

  it("rejects an invalid tag and shows an error", () => {
    const onAdd = vi.fn();
    render(<TagInput tags={[]} onAdd={onAdd} onRemove={vi.fn()} />);

    const input = screen.getByTestId("tag-input");
    fireEvent.change(input, { target: { value: "bad tag" } });
    fireEvent.keyDown(input, { key: "Enter" });

    expect(onAdd).not.toHaveBeenCalled();
    expect(screen.getByRole("alert")).toBeDefined();
  });

  it("does not re-add a tag that is already present", () => {
    const onAdd = vi.fn();
    render(<TagInput tags={["prod"]} onAdd={onAdd} onRemove={vi.fn()} />);

    const input = screen.getByTestId("tag-input");
    fireEvent.change(input, { target: { value: "prod" } });
    fireEvent.keyDown(input, { key: "Enter" });

    expect(onAdd).not.toHaveBeenCalled();
  });

  it("removes a tag via its chip button", () => {
    const onRemove = vi.fn();
    render(
      <TagInput tags={["prod", "defi"]} onAdd={vi.fn()} onRemove={onRemove} />
    );

    fireEvent.click(screen.getByLabelText("Remove tag prod"));

    expect(onRemove).toHaveBeenCalledWith("prod");
  });

  it("removes the last tag on Backspace when the input is empty", () => {
    const onRemove = vi.fn();
    render(
      <TagInput tags={["prod", "defi"]} onAdd={vi.fn()} onRemove={onRemove} />
    );

    fireEvent.keyDown(screen.getByTestId("tag-input"), { key: "Backspace" });

    expect(onRemove).toHaveBeenCalledWith("defi");
  });

  it("surfaces a server error passed by the parent", () => {
    render(
      <TagInput
        tags={[]}
        onAdd={vi.fn()}
        onRemove={vi.fn()}
        error="You need a contributor identity to edit tags."
      />
    );
    expect(screen.getByRole("alert")).toBeDefined();
  });

  describe("rejected tag messages (#969)", () => {
    function submit(value: string) {
      const input = screen.getByTestId("tag-input") as HTMLInputElement;
      input.focus();
      fireEvent.change(input, { target: { value } });
      fireEvent.keyDown(input, { key: "Enter" });
      return input;
    }

    it("explains a duplicate, keeps focus and leaves the text to correct", () => {
      const onAdd = vi.fn();
      render(<TagInput tags={["prod"]} onAdd={onAdd} onRemove={vi.fn()} />);

      const input = submit(" Prod ");

      expect(onAdd).not.toHaveBeenCalled();
      expect(screen.getByRole("alert")).toHaveTextContent(
        '"prod" is already a tag on this contract.'
      );
      expect(input).toHaveFocus();
      expect(input.value).toBe(" Prod ");
      expect(input).toHaveAttribute("aria-invalid", "true");
    });

    it("explains invalid characters and keeps focus", () => {
      const onAdd = vi.fn();
      render(<TagInput tags={[]} onAdd={onAdd} onRemove={vi.fn()} />);

      const input = submit("bad tag");

      expect(onAdd).not.toHaveBeenCalled();
      expect(screen.getByRole("alert")).toHaveTextContent(
        "Tags use 1-32 characters: a-z, 0-9, - and _, starting with a letter or digit."
      );
      expect(input).toHaveFocus();
    });

    it("explains the length limit separately from invalid characters", () => {
      const onAdd = vi.fn();
      render(<TagInput tags={[]} onAdd={onAdd} onRemove={vi.fn()} />);

      const input = submit("a".repeat(33));

      expect(onAdd).not.toHaveBeenCalled();
      expect(screen.getByRole("alert")).toHaveTextContent(
        "Tags can be at most 32 characters long."
      );
      expect(input).toHaveFocus();
    });

    it("accepts a tag at exactly the length limit", () => {
      const onAdd = vi.fn();
      render(<TagInput tags={[]} onAdd={onAdd} onRemove={vi.fn()} />);

      submit("a".repeat(32));

      expect(onAdd).toHaveBeenCalledWith("a".repeat(32));
      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    });

    it("links the message to the input for screen readers", () => {
      render(<TagInput tags={["prod"]} onAdd={vi.fn()} onRemove={vi.fn()} />);

      const input = submit("prod");
      const message = screen.getByRole("alert");

      expect(message.id).not.toBe("");
      expect(input).toHaveAttribute("aria-describedby", message.id);
    });

    it("clears the stale warning once the text is edited into a valid tag", () => {
      const onAdd = vi.fn();
      render(<TagInput tags={["prod"]} onAdd={onAdd} onRemove={vi.fn()} />);

      const input = submit("prod");
      expect(screen.getByRole("alert")).toBeInTheDocument();

      fireEvent.change(input, { target: { value: "prod-eu" } });
      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
      expect(input).not.toHaveAttribute("aria-invalid");
      expect(input).not.toHaveAttribute("aria-describedby");

      fireEvent.keyDown(input, { key: "Enter" });
      expect(onAdd).toHaveBeenCalledWith("prod-eu");
      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    });
  });
});
