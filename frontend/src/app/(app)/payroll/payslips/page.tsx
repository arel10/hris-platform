import { redirect } from "next/navigation";
import { requireMe } from "@/lib/server";
import { can, scopeOf } from "@/lib/types";
import { PayslipsClient } from "./payslips-client";

export default async function PayslipsPage() {
  const me = await requireMe();
  if (!can(me, "payslip.read")) {
    redirect("/forbidden");
  }
  return <PayslipsClient isAllScope={scopeOf(me, "payslip.read") === "ALL"} />;
}
