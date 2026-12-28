import type { Metadata } from "next";
import { Suspense } from "react";
import { Skeleton } from "@/components/parts";
import { HistoryView } from "@/views/history";

export const metadata: Metadata = { title: "History" };

export default function Page() {
  return (
    <Suspense fallback={<Skeleton />}>
      <HistoryView />
    </Suspense>
  );
}
