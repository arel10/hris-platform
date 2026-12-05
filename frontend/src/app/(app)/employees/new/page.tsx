import { requireMe } from "@/lib/server";
import { can } from "@/lib/types";
import { NewEmployeeClient } from "./new-employee-client";

export default async function NewEmployeePage() {
  const me = await requireMe("employee.create");
  return <NewEmployeeClient canAssignRole={can(me, "system.manage")} />;
}
