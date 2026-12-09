import http from "k6/http";
import { check, sleep } from "k6";
import { Trend } from "k6/metrics";

// Skrip k6: Uji kalkulasi batch payroll 500 karyawan (< 15 detik sesuai SRS NFR-002).
// Jalankan:
//   BASE_URL=https://staging.hris.example.co.id \
//   FINANCE_ACCESS_TOKEN=<jwt-finance> \
//   PERIOD_ID=<uuid-periode-draft> \
//   k6 run tests/load/k6_payroll_500.js

const BASE_URL = (__ENV.BASE_URL || "http://localhost:8080").replace(/\/+$/, "");
const ORIGIN = __ENV.ORIGIN || BASE_URL;
const FINANCE_TOKEN = __ENV.FINANCE_ACCESS_TOKEN || "";
const PERIOD_ID = __ENV.PERIOD_ID || "";

const payrollCalcDuration = new Trend("payroll_calculate_duration_ms", true);

export const options = {
  vus: 1,
  iterations: 1,
  thresholds: {
    http_req_failed: ["rate==0"],
    payroll_calculate_duration_ms: ["max<15000"],
  },
};

export default function () {
  if (!FINANCE_TOKEN || !PERIOD_ID) {
    throw new Error("FINANCE_ACCESS_TOKEN dan PERIOD_ID wajib diisi.");
  }
  const headers = {
    "Content-Type": "application/json",
    Origin: ORIGIN,
    Cookie: `hris_access=${FINANCE_TOKEN}`,
  };

  const t0 = Date.now();
  const trig = http.post(`${BASE_URL}/api/v1/payroll/periods/${PERIOD_ID}/calculate`, null, { headers });
  check(trig, { "trigger 202 Accepted": (r) => r.status === 202 });

  let status = "CALCULATING";
  for (let i = 0; i < 120; i++) {
    sleep(0.25);
    const poll = http.get(`${BASE_URL}/api/v1/payroll/periods/${PERIOD_ID}`, { headers });
    check(poll, { "poll 200 OK": (r) => r.status === 200 });
    const body = poll.json();
    status = body && body.data ? body.data.status : "";
    if (status === "CALCULATED" || status === "DRAFT") {
      break;
    }
  }
  const elapsed = Date.now() - t0;
  payrollCalcDuration.add(elapsed);

  check(status, {
    "status akhir CALCULATED": (s) => s === "CALCULATED",
    "durasi < 15 detik (NFR-002)": () => elapsed < 15000,
  });
}
