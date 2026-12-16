import { useEffect, useId, useRef, useState } from "react";
import { useNavigate } from "react-router";
import { useAccount } from "./AuthGate";
import { IconLogout, IconSettings } from "./Icons";
import { useT } from "../i18n";

/** Sidebar footer account trigger and popover menu (Header + Settings + Log out). */
export function AccountMenu({ onNavigate }: { onNavigate?: () => void }) {
  const { user, loggingOut, logout } = useAccount();
  const { t } = useT();
  const nav = useNavigate();
  const [open, setOpen] = useState(false);
  const [imageFailed, setImageFailed] = useState(false);
  const root = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const firstItem = useRef<HTMLButtonElement>(null);
  const menuId = useId();
  const label = user.name || user.email;
  const words = label.trim().split(/\s+/u);
  const initials = `${words[0]?.[0] ?? ""}${words.length > 1 ? words.at(-1)?.[0] ?? "" : ""}`.toLocaleUpperCase();

  useEffect(() => {
    if (!open) return;
    firstItem.current?.focus();
    const outside = (event: PointerEvent) => {
      if (event.target instanceof Node && !root.current?.contains(event.target)) setOpen(false);
    };
    const escape = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        setOpen(false);
        trigger.current?.focus();
      }
    };
    document.addEventListener("pointerdown", outside);
    document.addEventListener("keydown", escape);
    return () => {
      document.removeEventListener("pointerdown", outside);
      document.removeEventListener("keydown", escape);
    };
  }, [open]);

  return (
    <div
      className="account-menu"
      ref={root}
      onBlur={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget)) setOpen(false);
      }}
    >
      <button
        ref={trigger}
        type="button"
        className="account-trigger"
        aria-label={t("auth.account")}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? menuId : undefined}
        onClick={() => setOpen((value) => !value)}
      >
        <span className="account-avatar">
          {user.picture && !imageFailed ? (
            <img src={user.picture} alt="" referrerPolicy="no-referrer" onError={() => setImageFailed(true)} />
          ) : (
            <span aria-hidden="true">{initials}</span>
          )}
        </span>
        <span className="account-meta">
          <span className="account-label">{label}</span>
          {user.email && user.email !== label && <span className="account-email">{user.email}</span>}
        </span>
        <span className="account-chevron" aria-hidden="true">⌄</span>
      </button>
      {open && (
        <div className="account-dropdown" id={menuId} role="menu" aria-label={t("auth.account")}>
          <div className="account-dropdown-head">
            <div className="account-label">{label}</div>
            {user.email && <div className="account-email">{user.email}</div>}
          </div>
          <button
            ref={firstItem}
            type="button"
            role="menuitem"
            onClick={() => {
              setOpen(false);
              onNavigate?.();
              void nav("/settings");
            }}
          >
            <IconSettings width={15} height={15} />
            <span>{t("nav.settings")}</span>
          </button>
          <button
            type="button"
            role="menuitem"
            className="menu-danger"
            disabled={loggingOut}
            onClick={() => void logout()}
          >
            <IconLogout width={15} height={15} />
            <span>{t("auth.logout")}</span>
          </button>
        </div>
      )}
    </div>
  );
}
