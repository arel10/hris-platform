import { requireMe } from "@/lib/server";
import { ProfileClient } from "./profile-client";

export default async function ProfilePage() {
  const me = await requireMe();
  return (
    <ProfileClient
      fullName={me.full_name}
      email={me.email}
      roleName={me.role.name}
      totpEnabled={me.totp_enabled}
      requires2FA={me.requires_2fa}
    />
  );
}
