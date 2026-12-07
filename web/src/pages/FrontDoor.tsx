import { Link } from "react-router-dom";
import { PLANT_DESK_URL } from "../plantDeskUrl";

/**
 * The front door: one line on what this is, then two cards, each leading with who the app is for
 * and ending on one Start here button. Plant Desk's is the primary (the role this leads with);
 * with no Plant Desk URL yet, Sasha's takes it. The decision trail sits one quiet line below.
 */
export default function FrontDoor() {
  const start = (primary: boolean) => (primary ? "btn door-start primary" : "btn door-start");
  return (
    <>
      <h1 className="door-title">Plant Desk + Reliability Console: one plant, two customers</h1>
      <p className="door-lede">
        Two working demos on one simulated plant: a customer-facing product, and an internal tool for the
        teams who run the plant.
      </p>
      <div className="door-cards">
        <section className="card door-card" aria-labelledby="door-pd">
          <h2 id="door-pd">Plant Desk</h2>
          <p className="door-who">
            For the product managers who own a site from requirements to power-on date.
          </p>
          <p>
            Turn a tenant&apos;s request into a plant spec, a power-on date and the effect of every change. In
            this model, flexible load buys speed to power.
          </p>
          <p className="door-action">
            {PLANT_DESK_URL ? (
              <a className={start(true)} href={`${PLANT_DESK_URL}/?guide=1`}>
                Start here: Pia&apos;s 90-second path
              </a>
            ) : (
              <span className="muted">Plant Desk: deploying soon</span>
            )}
          </p>
        </section>
        <section className="card door-card" aria-labelledby="door-console">
          <h2 id="door-console">Reliability Console</h2>
          <p className="door-who">For seven kinds of internal customer, from SREs to compliance.</p>
          <p>
            An internal tool built as a product: test a utility flexibility request in a simulated plant, and
            approve a change only with evidence.
          </p>
          <p className="door-aside">
            <Link to="/brief">Read the internal product brief</Link>
          </p>
          <p className="door-action">
            <Link className={start(!PLANT_DESK_URL)} to="/console?guide=1">
              Start here: Sasha&apos;s 90-second path
            </Link>
          </p>
        </section>
      </div>
      <p className="door-foot">
        <Link to="/assumptions">One source of truth</Link>: both apps read their shared facts from one file,
        and a test fails if they disagree. <Link to="/trail">How the product calls were made</Link>
      </p>
    </>
  );
}
