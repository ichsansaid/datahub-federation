import process from "process";

export const GOVERNANCE_API_URL =
  process.env.NEXT_PUBLIC_GOVERNANCE_API_URL || "http://localhost:8079";
