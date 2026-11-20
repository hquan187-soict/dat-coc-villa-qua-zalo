"use client";
/** Connects the admin top bar to auth state so unauthenticated login screens hide nav links. */
import { useAuth } from "../auth/auth_context";
import { LogoutButton } from "../auth/logout_button";
import { AdminNav } from "./admin_nav";

export function AdminHeader() {
  const { me } = useAuth();
  return <AdminNav authenticated={Boolean(me)} actions={me ? <LogoutButton /> : undefined} />;
}
