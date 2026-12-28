import type { Metadata } from "next";
import { Suspense } from "react";
import { Skeleton } from "@/components/parts";
import { RulesView } from "@/views/rules";

export const metadata: Metadata = { title: "Rules" };

export default function Page() {
  return (
    <Suspense fallback={<Skeleton />}>
      <RulesView />
    </Suspense>
  );
}
