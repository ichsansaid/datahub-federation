"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

const navItems = [
  { href: "/", label: "Dashboard", icon: "📊" },
  { href: "/services", label: "Services", icon: "🔌" },
  { href: "/tenants", label: "Tenants", icon: "👥" },
  { href: "/relations", label: "Relations", icon: "🔗" },
  { href: "/views", label: "Views", icon: "👁️" },
  { href: "/schemas", label: "Schemas", icon: "📋" },
  { href: "/audit", label: "Audit Logs", icon: "📝" },
  { href: "/playground", label: "Playground", icon: "🧪" },
];

export function Sidebar() {
  const pathname = usePathname();

  return (
    <aside className="w-64 bg-gray-900 text-white min-h-screen flex flex-col">
      <div className="p-4 border-b border-gray-700">
        <h1 className="text-xl font-bold">DataHub</h1>
        <p className="text-xs text-gray-400 mt-1">Governance Dashboard</p>
      </div>
      <nav className="flex-1 p-4 space-y-1">
        {navItems.map((item) => {
          const isActive =
            item.href === "/"
              ? pathname === "/"
              : pathname.startsWith(item.href);

          return (
            <Link
              key={item.href}
              href={item.href}
              className={`flex items-center gap-3 px-3 py-2 rounded-md text-sm transition-colors ${
                isActive
                  ? "bg-gray-700 text-white"
                  : "text-gray-300 hover:bg-gray-800 hover:text-white"
              }`}
            >
              <span>{item.icon}</span>
              <span>{item.label}</span>
            </Link>
          );
        })}
      </nav>
    </aside>
  );
}
