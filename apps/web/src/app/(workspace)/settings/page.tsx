"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { apiClient, extractErrorMessage } from "@/lib/api-client";
import { useAuthStore } from "@/features/auth/store";

export default function SettingsPage() {
  const router = useRouter();
  const queryClient = useQueryClient();
  const user = useAuthStore((s) => s.user);
  const updateUser = useAuthStore((s) => s.updateUser);
  const setSession = useAuthStore((s) => s.setSession);
  const clearSession = useAuthStore((s) => s.clearSession);

  const [fullName, setFullName] = useState(user?.full_name ?? "");
  const [nameMsg, setNameMsg] = useState<string | null>(null);
  const [nameErr, setNameErr] = useState<string | null>(null);
  const [nameBusy, setNameBusy] = useState(false);

  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [pwMsg, setPwMsg] = useState<string | null>(null);
  const [pwErr, setPwErr] = useState<string | null>(null);
  const [pwBusy, setPwBusy] = useState(false);

  const [deletePassword, setDeletePassword] = useState("");
  const [deleteConfirm, setDeleteConfirm] = useState("");
  const [delErr, setDelErr] = useState<string | null>(null);
  const [delBusy, setDelBusy] = useState(false);

  const handleUpdateName = async (e: React.FormEvent) => {
    e.preventDefault();
    setNameMsg(null);
    setNameErr(null);
    if (!fullName.trim()) {
      setNameErr("Nama lengkap wajib diisi.");
      return;
    }
    setNameBusy(true);
    try {
      const { data, error } = await apiClient.PATCH("/me", {
        body: { full_name: fullName.trim() },
      });
      if (error || !data) {
        setNameErr(extractErrorMessage(error));
        return;
      }
      updateUser(data.data);
      setNameMsg("Nama profil berhasil diperbarui.");
    } finally {
      setNameBusy(false);
    }
  };

  const handleChangePassword = async (e: React.FormEvent) => {
    e.preventDefault();
    setPwMsg(null);
    setPwErr(null);
    if (new TextEncoder().encode(newPassword).length < 8) {
      setPwErr("Kata sandi baru minimal 8 karakter.");
      return;
    }
    setPwBusy(true);
    try {
      const { data, error } = await apiClient.PUT("/me/password", {
        body: {
          current_password: currentPassword,
          new_password: newPassword,
        },
      });
      if (error || !data) {
        setPwErr(extractErrorMessage(error));
        return;
      }
      setSession(data.data.access_token, data.data.user);
      setCurrentPassword("");
      setNewPassword("");
      setPwMsg("Kata sandi diubah. Semua sesi di perangkat lain telah dicabut.");
    } finally {
      setPwBusy(false);
    }
  };

  const handleDeleteAccount = async (e: React.FormEvent) => {
    e.preventDefault();
    setDelErr(null);
    if (deleteConfirm.trim().toUpperCase() !== "HAPUS") {
      setDelErr('Ketik kata "HAPUS" untuk mengonfirmasi penghapusan akun.');
      return;
    }
    if (!deletePassword) {
      setDelErr("Masukkan kata sandi kamu untuk verifikasi.");
      return;
    }
    setDelBusy(true);
    try {
      const { error } = await apiClient.POST("/me/delete", {
        body: { password: deletePassword },
      });
      if (error) {
        setDelErr(extractErrorMessage(error));
        return;
      }
      clearSession();
      queryClient.removeQueries({ queryKey: ["me"] });
      router.replace("/");
    } finally {
      setDelBusy(false);
    }
  };

  return (
    <div className="max-w-[680px] space-y-6">
      <div className="apple-card p-6 sm:p-8">
        <h1 className="apple-display text-3xl text-[#1d1d1f]">
          Pengaturan Akun
        </h1>
        <p className="mt-1.5 text-sm text-[#515154]">
          Kelola nama profil, kata sandi, dan hak penghapusan data pribadi kamu.
        </p>

        <form onSubmit={handleUpdateName} className="mt-6 space-y-4">
          <div>
            <label
              htmlFor="settings-email"
              className="mb-1.5 block text-xs font-medium text-[#515154]"
            >
              Email (tidak dapat diubah)
            </label>
            <input
              id="settings-email"
              type="email"
              disabled
              value={user?.email ?? ""}
              className="apple-input bg-[#f5f5f7] text-[#6e6e73]"
            />
          </div>

          <div>
            <label
              htmlFor="settings-name"
              className="mb-1.5 block text-xs font-medium text-[#515154]"
            >
              Nama lengkap
            </label>
            <input
              id="settings-name"
              type="text"
              required
              value={fullName}
              onChange={(e) => setFullName(e.target.value)}
              className="apple-input"
            />
          </div>

          {nameMsg && (
            <p
              role="status"
              className="rounded-xl border border-[#0071e3]/30 bg-[#eef5ff] px-4 py-2.5 text-sm"
            >
              {nameMsg}
            </p>
          )}
          {nameErr && (
            <p
              role="alert"
              className="rounded-xl border border-[#c92a2a]/30 bg-[#fff5f5] px-4 py-2.5 text-sm text-[#c92a2a]"
            >
              {nameErr}
            </p>
          )}

          <button type="submit" disabled={nameBusy} className="apple-pill-primary">
            {nameBusy ? "Menyimpan..." : "Simpan Nama"}
          </button>
        </form>
      </div>

      <section aria-labelledby="settings-pw-h" className="apple-card p-6 sm:p-8">
        <h2 id="settings-pw-h" className="text-lg font-semibold text-[#1d1d1f]">
          Ganti Kata Sandi
        </h2>
        <form onSubmit={handleChangePassword} className="mt-4 space-y-4">
          <div>
            <label
              htmlFor="settings-cur-pw"
              className="mb-1.5 block text-xs font-medium text-[#515154]"
            >
              Kata sandi saat ini
            </label>
            <input
              id="settings-cur-pw"
              type="password"
              autoComplete="current-password"
              required
              value={currentPassword}
              onChange={(e) => setCurrentPassword(e.target.value)}
              className="apple-input"
            />
          </div>

          <div>
            <label
              htmlFor="settings-new-pw"
              className="mb-1.5 block text-xs font-medium text-[#515154]"
            >
              Kata sandi baru (minimal 8 karakter)
            </label>
            <input
              id="settings-new-pw"
              type="password"
              autoComplete="new-password"
              required
              value={newPassword}
              onChange={(e) => setNewPassword(e.target.value)}
              className="apple-input"
            />
          </div>

          {pwMsg && (
            <p
              role="status"
              className="rounded-xl border border-[#0071e3]/30 bg-[#eef5ff] px-4 py-2.5 text-sm"
            >
              {pwMsg}
            </p>
          )}
          {pwErr && (
            <p
              role="alert"
              className="rounded-xl border border-[#c92a2a]/30 bg-[#fff5f5] px-4 py-2.5 text-sm text-[#c92a2a]"
            >
              {pwErr}
            </p>
          )}

          <button type="submit" disabled={pwBusy} className="apple-pill-outline">
            {pwBusy ? "Memperbarui..." : "Perbarui Kata Sandi"}
          </button>
        </form>
      </section>

      <section
        aria-labelledby="settings-del-h"
        className="rounded-[24px] border border-[#c92a2a]/35 bg-[#fff5f5] p-6 sm:p-8"
      >
        <h2 id="settings-del-h" className="text-lg font-semibold text-[#c92a2a]">
          Hapus Akun Permanen
        </h2>
        <p className="mt-1.5 text-sm text-[#1d1d1f]">
          Tindakan ini tidak dapat dibatalkan. Profil, skill tersimpan,
          bookmark, dan seluruh riwayat analisis kamu akan langsung dihapus dari
          database.
        </p>

        <form onSubmit={handleDeleteAccount} className="mt-5 space-y-4">
          <div>
            <label
              htmlFor="settings-del-confirm"
              className="mb-1.5 block text-xs font-medium text-[#1d1d1f]"
            >
              Ketik HAPUS untuk konfirmasi
            </label>
            <input
              id="settings-del-confirm"
              type="text"
              required
              value={deleteConfirm}
              onChange={(e) => setDeleteConfirm(e.target.value)}
              placeholder="HAPUS"
              className="apple-input"
            />
          </div>

          <div>
            <label
              htmlFor="settings-del-pw"
              className="mb-1.5 block text-xs font-medium text-[#1d1d1f]"
            >
              Kata sandi akun
            </label>
            <input
              id="settings-del-pw"
              type="password"
              autoComplete="current-password"
              required
              value={deletePassword}
              onChange={(e) => setDeletePassword(e.target.value)}
              className="apple-input"
            />
          </div>

          {delErr && (
            <p role="alert" className="text-sm font-medium text-[#c92a2a]">
              {delErr}
            </p>
          )}

          <button
            type="submit"
            disabled={delBusy}
            className="min-h-[44px] rounded-full bg-[#c92a2a] px-6 text-sm font-medium text-white hover:bg-[#a61e1e] disabled:opacity-50"
          >
            {delBusy ? "Menghapus..." : "Hapus Akun Permanen"}
          </button>
        </form>
      </section>
    </div>
  );
}
