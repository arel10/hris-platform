import { requireMe } from "@/lib/server";
import { UsersClient } from "./users-client";

export default async function UsersPage() {
  const me = await requireMe("system.manage");
  return <UsersClient selfId={me.id} />;
}
