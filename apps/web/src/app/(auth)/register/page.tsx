import type { Metadata } from "next";
import { RegisterClient } from "@/features/auth/RegisterClient";

export const metadata: Metadata = {
  title: "Daftar Akun",
  robots: { index: false, follow: false },
};

export default function RegisterPage() {
  return <RegisterClient />;
}
