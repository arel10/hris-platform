import { redirect } from "next/navigation";
import { requireMe } from "@/lib/server";

// Form tambah karyawan kini dibuka sebagai modal dari halaman daftar karyawan.
export default async function NewEmployeePage() {
  await requireMe("employee.create");
  redirect("/employees");
}
