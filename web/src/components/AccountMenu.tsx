import { useEffect, useId, useRef, useState } from "react";
import { useAccount } from "./AuthGate";
import { useT } from "../i18n";

/** Shows the user's avatar and an accessible dropdown containing their name and logout action. */
export function AccountMenu() {
  const { user, loggingOut, logout } = useAccount();
  const { t } = useT();
  const [open, setOpen] = useState(false);
  const [imageFailed, setImageFailed] = useState(false);
  const root = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const logoutButton = useRef<HTMLButtonElement>(null);
  const menuId = useId();
  const label = user.name || user.email;
  const words = label.trim().split(/\s+/u);
  const initials = `${words[0]?.[0] ?? ""}${words.length > 1 ? words.at(-1)?.[0] ?? "" : ""}`.toLocaleUpperCase();

  useEffect(() => {
    if (!open) return;
    logoutButton.current?.focus();
    /** Dismisses the dropdown when a pointer interaction occurs elsewhere. */
    const outside = (event: PointerEvent) => {
      if (event.target instanceof Node && !root.current?.contains(event.target)) setOpen(false);
    };
    /** Escape restores focus to the avatar button after dismissing its menu. */
    const escape = (event: KeyboardEvent) => {
      if (event.key === "Escape") { setOpen(false); trigger.current?.focus(); }
    };
    document.addEventListener("pointerdown", outside);
    document.addEventListener("keydown", escape);
    return () => {
      document.removeEventListener("pointerdown", outside);
      document.removeEventListener("keydown", escape);
    };
  }, [open]);

  return (
    <div className="account-menu" ref={root} onBlur={(event) => {
      if (!event.currentTarget.contains(event.relatedTarget)) setOpen(false);
    }}>
      <button ref={trigger} type="button" className="account-avatar" aria-label={t("auth.account")}
        aria-haspopup="menu" aria-expanded={open} aria-controls={open ? menuId : undefined}
        onClick={() => setOpen((value) => !value)}>
        {user.picture && !imageFailed
          ? <img src={user.picture} alt="" referrerPolicy="no-referrer" onError={() => setImageFailed(true)} />
          : <span aria-hidden="true">{initials}</span>}
      </button>
      {open && (
        <div className="account-dropdown" id={menuId} role="menu" aria-label={t("auth.account")}>
          <p className="account-name">{label}</p>
          <button ref={logoutButton} type="button" role="menuitem" disabled={loggingOut} onClick={() => void logout()}>
            {t("auth.logout")}
          </button>
        </div>
      )}
    </div>
  );
}
