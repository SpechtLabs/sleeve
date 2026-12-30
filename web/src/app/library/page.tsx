import type { Metadata } from "next";
import { Suspense } from "react";
import { Skeleton } from "@/components/parts";
import { LibraryView } from "@/views/library/library";

export const metadata: Metadata = { title: "Library" };

export default function Page() {
  return (
    <Suspense fallback={<Skeleton />}>
      <LibraryView />
    </Suspense>
  );
}
