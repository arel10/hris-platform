import http from "k6/http";
import { check } from "k6";
import { SharedArray } from "k6/data";
import { scenario } from "k6/execution";

// Skrip k6: Simulasi 500 karyawan check-in serentak pada puncak pukul 08:00 WIB (SRS NFR-001).
// Target: P95 < 500 ms, 0% kegagalan (error rate == 0).
//
// Jalankan:
//   BASE_URL=https://staging.hris.example.co.id \
//   TOKENS_FILE=./tokens_500.json \
//   k6 run tests/load/k6_checkin_500.js

const BASE_URL = (__ENV.BASE_URL || "http://localhost:8080").replace(/\/+$/, "");
const ORIGIN = __ENV.ORIGIN || BASE_URL;
const LAT = Number(__ENV.OFFICE_LAT || "-6.2088");
const LNG = Number(__ENV.OFFICE_LNG || "106.8456");

const tokens = new SharedArray("employee_tokens", () => {
  const path = __ENV.TOKENS_FILE || "./tokens_500.json";
  return JSON.parse(open(path));
});

export const options = {
  scenarios: {
    morning_rush_500: {
      executor: "shared-iterations",
      vus: 50,
      iterations: tokens.length,
      maxDuration: "2m",
    },
  },
  thresholds: {
    http_req_failed: ["rate==0"],
    http_req_duration: ["p(95)<500", "p(99)<1000"],
  },
};

export default function () {
  const entry = tokens[scenario.iterationInTest % tokens.length];
  const payload = JSON.stringify({
    work_mode: "OFFICE",
    latitude: LAT,
    longitude: LNG,
    gps_accuracy_meters: 12,
    notes: "k6 morning rush load test",
  });

  const res = http.post(`${BASE_URL}/api/v1/attendance/check-in`, payload, {
    headers: {
      "Content-Type": "application/json",
      Origin: ORIGIN,
      Cookie: `hris_access=${entry.access_token}`,
    },
    tags: { endpoint: "attendance_checkin" },
  });

  check(res, {
    "status 201 Created": (r) => r.status === 201,
    "tidak ada 5xx": (r) => r.status < 500,
  });
}
