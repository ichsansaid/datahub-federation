import fc from "fast-check";
import { describe, it, expect } from "vitest";
import {
  getAutoDismissDuration,
  ToastSeverity,
} from "../../src/shared/components/toast/toast-context";

/**
 * Property 12: Toast Auto-Dismiss Behavior
 * - success/info auto-dismiss after 5s
 * - error/warning stay until dismissed
 *
 * **Validates: Requirements 10.3**
 */
describe("Property 12: Toast Auto-Dismiss Behavior", () => {
  const autoDismissSeverities: ToastSeverity[] = ["success", "info"];
  const manualDismissSeverities: ToastSeverity[] = ["error", "warning"];
  const allSeverities: ToastSeverity[] = [
    "success",
    "info",
    "error",
    "warning",
  ];

  const autoDismissSeverityArb = fc.constantFrom<ToastSeverity>(
    ...autoDismissSeverities
  );
  const manualDismissSeverityArb = fc.constantFrom<ToastSeverity>(
    ...manualDismissSeverities
  );
  const anySeverityArb = fc.constantFrom<ToastSeverity>(...allSeverities);

  it("success and info toasts always have auto-dismiss duration of 5000ms", () => {
    fc.assert(
      fc.property(autoDismissSeverityArb, (severity) => {
        const duration = getAutoDismissDuration(severity);
        expect(duration).toBe(5000);
      })
    );
  });

  it("error and warning toasts always have undefined duration (manual dismiss required)", () => {
    fc.assert(
      fc.property(manualDismissSeverityArb, (severity) => {
        const duration = getAutoDismissDuration(severity);
        expect(duration).toBeUndefined();
      })
    );
  });

  it("auto-dismiss behavior is deterministic — same severity always produces same duration", () => {
    fc.assert(
      fc.property(anySeverityArb, (severity) => {
        const duration1 = getAutoDismissDuration(severity);
        const duration2 = getAutoDismissDuration(severity);
        expect(duration1).toBe(duration2);
      })
    );
  });

  it("every severity maps to either 5000ms or undefined — no other values", () => {
    fc.assert(
      fc.property(anySeverityArb, (severity) => {
        const duration = getAutoDismissDuration(severity);
        expect(duration === 5000 || duration === undefined).toBe(true);
      })
    );
  });

  it("auto-dismiss partition is exhaustive — all severities are covered", () => {
    fc.assert(
      fc.property(anySeverityArb, (severity) => {
        const duration = getAutoDismissDuration(severity);
        if (severity === "success" || severity === "info") {
          expect(duration).toBe(5000);
        } else {
          expect(duration).toBeUndefined();
        }
      })
    );
  });
});
