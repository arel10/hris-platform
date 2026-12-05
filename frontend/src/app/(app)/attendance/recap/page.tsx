import { redirect } from "next/navigation";
import { requireMe } from "@/lib/server";
import { can } from "@/lib/types";
import { RecapClient } from "./recap-client";

export default async function AttendanceRecapPage() {
  const me = await requireMe();
  if (!can(me, "attendance.recap")) {
    redirect("/forbidden");
  }
  return <RecapClient canExport={can(me, "attendance.export")} />;
}
