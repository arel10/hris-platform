import { redirect } from "next/navigation";
import { requireMe } from "@/lib/server";
import { scopeOf } from "@/lib/types";
import { LeaveSettingsClient } from "./leave-settings-client";

export default async function LeaveSettingsPage() {
  const me = await requireMe();
  if (scopeOf(me, "leave.config") !== "ALL") {
    redirect("/forbidden");
  }
  return <LeaveSettingsClient />;
}
