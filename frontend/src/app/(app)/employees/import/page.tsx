import { redirect } from "next/navigation";
import { requireMe } from "@/lib/server";
import { scopeOf } from "@/lib/types";
import { ImportClient } from "./import-client";

export default async function ImportEmployeesPage() {
  const me = await requireMe("employee.import");
  if (scopeOf(me, "employee.import") !== "ALL") redirect("/forbidden");
  return <ImportClient />;
}
