"use client";

import { logout } from "@/lib/api";

export function LogoutButton() {
  return (
    <button onClick={() => logout()} className="mt-2 text-sm font-medium text-zinc-600 hover:text-zinc-900 hover:underline">
      Keluar
    </button>
  );
}
