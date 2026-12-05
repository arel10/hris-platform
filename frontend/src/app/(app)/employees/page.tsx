import { requireMe } from "@/lib/server";
import { can, scopeOf } from "@/lib/types";
import { EmployeesClient } from "./employees-client";

export default async function EmployeesPage() {
  const me = await requireMe("employee.read");
  return (
    <EmployeesClient
      readScope={scopeOf(me, "employee.read")}
      canCreate={can(me, "employee.create")}
      canImport={scopeOf(me, "employee.import") === "ALL"}
      canExport={can(me, "employee.export")}
    />
  );
}
