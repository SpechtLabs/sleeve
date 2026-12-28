"use client";

import Link from "next/link";
import { useState } from "react";
import { Note, Skeleton } from "@/components/parts";
import { send } from "@/lib/client";
import { dayName, plural } from "@/lib/format";
import { useLive, useLoad } from "@/lib/live";
import type { Rule } from "@/lib/types";

export function RulesView() {
  const { rev, say } = useLive();
  const rules = useLoad<Rule[] | null>("/api/rules", rev.inbox);
  const [problem, setProblem] = useState<string>();
  const list = rules.data ?? [];

  const remove = (rule: Rule) => {
    send("DELETE", `/api/rules/${rule.id}`).then(
      () => {
        setProblem(undefined);
        say(`Deleted the rule for ${rule.pattern}. Files it already filed stay where they are.`);
        rules.reload();
      },
      (cause: Error) => setProblem(cause.message),
    );
  };

  return (
    <>
      <div className="page-head">
        <Link className="link" href="/inbox">
          Back to the inbox
        </Link>
        <h1 className="t-page">Rules that answer for you</h1>
        <p className="lede">
          Each rule began as a decision you made in the inbox. A rule steps aside when a fingerprint contradicts it, and
          the file comes to you instead.
        </p>
      </div>
      {rules.error && <Note kind="bad" title={rules.error} />}
      {problem && <Note kind="bad" title={problem} />}
      {rules.loading && !rules.data && <Skeleton label="Reading the rules" />}
      {rules.data && !list.length && (
        <div className="empty">
          <p>No rules yet. When you decide a single in the inbox, you can tick “Do this for every file like it”.</p>
        </div>
      )}
      {list.length > 0 && (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th scope="col">When a file name contains</th>
                <th scope="col">sleeve files it as</th>
                <th scope="col">Used</th>
                <th scope="col">Since</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {list.map((rule) => (
                <tr key={rule.id}>
                  <td>
                    <b>{rule.pattern}</b>
                  </td>
                  <td>Artist {rule.artist}. The title is what's left of the name.</td>
                  <td className="num quiet">{plural(rule.uses, "time")}</td>
                  <td className="num quiet">{dayName(rule.created)}</td>
                  <td className="act">
                    <button type="button" className="link" onClick={() => remove(rule)}>
                      Delete
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  );
}
