import { describe, it, expect, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import { FormField } from "../src/shared/components/form-field";

describe("FormField", () => {
  const defaultProps = {
    label: "Username",
    name: "username",
    value: "",
    onChange: vi.fn(),
    error: null,
  };

  it("renders label and input", () => {
    render(<FormField {...defaultProps} />);
    expect(screen.getByLabelText("Username")).toBeInTheDocument();
  });

  it("does not show error message when error is null", () => {
    render(<FormField {...defaultProps} error={null} />);
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("shows error message when error is provided", () => {
    render(<FormField {...defaultProps} error="This field is required" />);
    expect(screen.getByRole("alert")).toHaveTextContent(
      "This field is required"
    );
  });

  it("applies red border class when error is present", () => {
    render(<FormField {...defaultProps} error="Error" />);
    const input = screen.getByLabelText("Username");
    expect(input.className).toContain("border-red-500");
  });

  it("applies normal border class when no error", () => {
    render(<FormField {...defaultProps} error={null} />);
    const input = screen.getByLabelText("Username");
    expect(input.className).toContain("border-gray-300");
    expect(input.className).not.toContain("border-red-500");
  });

  it("sets aria-invalid when error is present", () => {
    render(<FormField {...defaultProps} error="Error" />);
    const input = screen.getByLabelText("Username");
    expect(input).toHaveAttribute("aria-invalid", "true");
  });

  it("sets aria-describedby linking to error message", () => {
    render(<FormField {...defaultProps} error="Error" />);
    const input = screen.getByLabelText("Username");
    expect(input).toHaveAttribute("aria-describedby", "username-error");
    expect(screen.getByRole("alert")).toHaveAttribute("id", "username-error");
  });

  it("renders with specified type", () => {
    render(<FormField {...defaultProps} type="password" />);
    const input = screen.getByLabelText("Username");
    expect(input).toHaveAttribute("type", "password");
  });

  it("renders with placeholder", () => {
    render(<FormField {...defaultProps} placeholder="Enter username" />);
    expect(
      screen.getByPlaceholderText("Enter username")
    ).toBeInTheDocument();
  });

  it("can be disabled", () => {
    render(<FormField {...defaultProps} disabled />);
    const input = screen.getByLabelText("Username");
    expect(input).toBeDisabled();
  });
});
