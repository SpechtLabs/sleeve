import type { Metadata } from "next";
import { Suspense } from "react";
import { Skeleton } from "@/components/parts";
import { GapsView } from "@/views/gaps";

export const metadata: Metadata = { title: "Gaps" };

export default function Page() {
  return (
    <Suspense fallback={<Skeleton />}>
      <GapsView />
    </Suspense>
  );
}
