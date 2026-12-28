"use client";

export default function PageError({ reset }: { error: Error; reset: () => void }) {
  return (
    <div role="alert" className="page-head">
      <h1 className="t-page">This page stopped working</h1>
      <p className="lede">
        Something in the page broke. That's a fault in sleeve's page, and it changed nothing in your library: the work
        on the NAS carries on.
      </p>
      <p>
        <button type="button" className="btn" onClick={reset}>
          Try again
        </button>
      </p>
    </div>
  );
}
