import { requireMe } from "@/lib/server";
import { RolesClient } from "./roles-client";

export default async function RolesPage() {
  await requireMe("system.manage");
  return <RolesClient />;
}
