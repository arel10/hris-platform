import { requireMe } from "@/lib/server";
import { AuditClient } from "./audit-client";

export default async function AuditLogsPage() {
  await requireMe("audit.read");
  return <AuditClient />;
}
