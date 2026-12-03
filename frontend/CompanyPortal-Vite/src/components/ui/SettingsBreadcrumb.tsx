import { Link } from "@tanstack/react-router";
import { Fragment } from "react";

export interface SettingsBreadcrumbItem {
  label: string;
  to?: string;
  params?: Record<string, string>;
  search?: Record<string, unknown>;
  /** Optional accessible aria-label override if needed by tests/screen readers */
  ariaLabel?: string;
}

export interface SettingsBreadcrumbProps {
  items: SettingsBreadcrumbItem[];
}

/**
 * Presentational Breadcrumb navigation component for Settings menu screens (/settings/*).
 * Renders an accessible `<nav aria-label="Breadcrumb">` list where items with `to` (except last)
 * are interactive TanStack Router `<Link>` elements and the final item is marked with `aria-current="page"`.
 */
export function SettingsBreadcrumb({ items }: SettingsBreadcrumbProps) {
  if (!items || items.length === 0) {
    return null;
  }

  return (
    <nav aria-label="Breadcrumb">
      <ol className="flex flex-wrap items-center gap-1.5 text-xs font-medium text-[var(--n-500)]">
        {items.map((item, index) => {
          const isLast = index === items.length - 1;
          const isLink = Boolean(item.to) && !isLast;

          return (
            <Fragment key={item.to ? `${item.to}-${index}` : `${item.label}-${index}`}>
              {isLink && item.to ? (
                <li>
                  <Link
                    to={item.to}
                    params={item.params}
                    search={item.search}
                    aria-label={item.ariaLabel}
                    className="inline-flex items-center min-h-[28px] rounded-[var(--radius-sm)] px-1 -mx-1 text-[var(--n-600)] transition-colors duration-150 hover:bg-[var(--red-50)] hover:text-[var(--red-600)] focus-visible:ring-2 focus-visible:ring-[var(--red-100)] outline-none"
                  >
                    {item.label}
                  </Link>
                </li>
              ) : (
                <li
                  aria-current={isLast ? "page" : undefined}
                  className={isLast ? "font-semibold text-[var(--n-900)]" : undefined}
                >
                  {item.label}
                </li>
              )}
              {!isLast && (
                <li aria-hidden="true" className="text-[var(--n-400)] select-none">
                  /
                </li>
              )}
            </Fragment>
          );
        })}
      </ol>
    </nav>
  );
}
