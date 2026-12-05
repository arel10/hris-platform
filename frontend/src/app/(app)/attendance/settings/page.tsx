import { redirect } from "next/navigation";
import { requireMe } from "@/lib/server";
import { scopeOf } from "@/lib/types";
import { SettingsClient } from "./settings-client";

export default async function AttendanceSettingsPage() {
  const me = await requireMe();
  if (scopeOf(me, "attendance.manage") !== "ALL") {
    redirect("/forbidden");
  }
  return <SettingsClient />;
}
