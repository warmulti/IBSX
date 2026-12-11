import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "IBS-Next | سیستم جامع اکانتینگ و RADIUS",
  description: "سیستم اکانتینگ، AAA و مدیریت هوشمند RASها (MikroTik، VPN، ISP)",
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="fa" dir="rtl" className="dark">
      <head>
        <link
          href="https://fonts.googleapis.com/css2?family=Vazirmatn:wght@300;400;500;600;700;800&display=swap"
          rel="stylesheet"
        />
      </head>
      <body className="min-h-screen bg-[#090d16] text-slate-100 antialiased selection:bg-cyan-500/30 selection:text-cyan-200">
        {children}
      </body>
    </html>
  );
}
