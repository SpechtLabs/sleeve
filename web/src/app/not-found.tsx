import Link from "next/link";

export default function NotFound() {
  return (
    <div className="page-head">
      <h1 className="t-page">There is no page at this address</h1>
      <p className="lede">The link may be old. Your music is where it was.</p>
      <p>
        <Link className="btn" href="/">
          Go to Drop
        </Link>
      </p>
    </div>
  );
}
