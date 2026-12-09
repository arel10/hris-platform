import { requireMe } from "@/lib/server";
import { SystemHealthClient } from "./system-health-client";

export default async function SystemHealthPage() {
  await requireMe("system.manage");
  return <SystemHealthClient />;
}
