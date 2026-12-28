import type { Metadata } from "next";
import { Suspense } from "react";
import { Skeleton } from "@/components/parts";
import { AtticView } from "@/views/attic";

export const metadata: Metadata = { title: "Attic" };

export default function Page() {
  return (
    <Suspense fallback={<Skeleton />}>
      <AtticView />
    </Suspense>
  );
}
