import type { Metadata } from "next";
import { Suspense } from "react";
import { Skeleton } from "@/components/parts";
import { InboxView } from "@/views/inbox";

export const metadata: Metadata = { title: "Inbox" };

export default function Page() {
  return (
    <Suspense fallback={<Skeleton />}>
      <InboxView />
    </Suspense>
  );
}
