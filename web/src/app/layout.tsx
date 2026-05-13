import type { Metadata } from "next";
import { Inter } from "next/font/google";
import "./globals.css";
import { AppShell } from "@components/layout/app-shell";
import { ToastProvider } from "@shared/components/toast/toast-context";
import { ToastContainer } from "@shared/components/toast/toast";

const inter = Inter({ subsets: ["latin"] });

export const metadata: Metadata = {
  title: "DataHub Governance Dashboard",
  description: "Manage services, tenants, views, relations, and schemas",
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="en">
      <body className={inter.className}>
        <ToastProvider>
          <AppShell>{children}</AppShell>
          <ToastContainer />
        </ToastProvider>
      </body>
    </html>
  );
}
