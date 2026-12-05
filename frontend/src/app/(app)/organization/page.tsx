import { requireMe } from "@/lib/server";
import { can } from "@/lib/types";
import { OrgClient } from "./org-client";

export default async function OrganizationPage() {
  const me = await requireMe("org.read");
  return <OrgClient canManage={can(me, "org.manage")} />;
}
