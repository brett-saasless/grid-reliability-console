import { useWorkspace } from "../store";

export function Method() {
  const { meta } = useWorkspace();
  return (
    <article>
      <h1>Method and sources</h1>
      <div className="notice">
        <strong>How the method is built.</strong> It joins two published practices: STPA hazard analysis as
        Google SRE applies it, and chaos experiments run in a digital twin (van Erp et al.). Using STPA's loss
        scenarios to choose between software chaos, a supervised GameDay and simulation-only is this tool's
        own step, so a rule only proposes a tier and a named controls or SRE engineer always confirms it.
      </div>
      <h2>The chain</h2>
      <ol>
        <li>
          <strong>STPA finds the scenarios.</strong> Model controllers, control actions and feedback paths;
          find unsafe control actions in four columns; find the loss scenarios behind each. Feedback paths
          matter as much as control paths. — Falzone and Treynor Sloss, <em>USENIX ;login:</em>, Dec 2024
          [verified].
        </li>
        <li>
          <strong>STPA applies to grid-scale Li-ion BESS.</strong> Sandia/PNNL/APS SAND2020-9360 (lineage)
          [verified].
        </li>
        <li>
          <strong>STPA output can drive simulation tests.</strong> Hazards as temporal assessments (trigger →
          delay → response holds for T), fault injection on feedback elements, linked tests re-run on Analyze.
          — Canny (MathWorks), MIT STAMP workshop, 2026-03-25 [verified; vendor practice, not peer-reviewed].
          Counterpoint: STPA's qualitative outputs resist automatic verification, which is why tiers are
          human-confirmed.
        </li>
        <li>
          <strong>Chaos experiments can run in a digital twin.</strong> Four steps: hypothesis and baseline,
          test in the twin, blast radius with design changes iterated in the twin, insights implemented in the
          real system; classes failure / disruption / disaster and phases anticipation / coping / adaptation.
          Twin fidelity is the main caveat. — van Erp et al., <em>Systems</em> 2026, 14, 608 [verified].
        </li>
        <li>
          <strong>Mainstream chaos engineering is production-software-centric.</strong> — Owotogbe et al.,
          arXiv 2412.01416 [abstract verified].
        </li>
        <li>
          <strong>Ride-through is specifiable in temporal logic.</strong> — SolVRT, arXiv 2608.07289 [abstract
          verified].
        </li>
        <li>
          <strong>Canonical fault parameters.</strong> 0.5 p.u. three-phase dip for 150 ms, 50 MW block, zero
          unserved IT energy. — Shamseldein, arXiv 2512.16497 [abstract verified].
        </li>
        <li>
          <strong>Attribution needs workload data at the POI.</strong> — Albustami et al., arXiv 2610.38216
          [abstract verified].
        </li>
      </ol>
      <h2>Standards and practice</h2>
      <ul>
        <li>
          NERC Level 2 (2025-09-09) and Level 3 (2026-05-04) alerts on computational loads: commissioning at
          full load, no load and ±10 % voltage; dynamic fault recorders; load models [verified]. FERC docket
          RD26-7-000 (2026-07-16) directs mandatory standards; content is not final, so the checklist is
          configurable.
        </li>
        <li>NFPA 855 (2026 ed.) and UL 9540A (6th ed.) — basis of the thermal-runaway hard rule.</li>
        <li>IEC 62443 zones and conduits — basis of the OT-zone hard rule.</li>
        <li>
          Google SRE Workbook — multiwindow, multi-burn-rate alerting. OpenSLO <code>openslo/v1</code> for
          interchange.
        </li>
      </ul>
      <h2>Hard rules (read-only for every persona)</h2>
      <table>
        <thead>
          <tr>
            <th>Rule</th>
            <th>Text</th>
            <th>Source</th>
          </tr>
        </thead>
        <tbody>
          {meta.hardRules.map((r) => (
            <tr key={r.id}>
              <td className="mono">{r.id}</td>
              <td>{r.text}</td>
              <td className="small">{r.source}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <h2>Tier-rule engine</h2>
      <ol className="small">
        <li>
          <span className="mono">hard.thermal-runaway</span> — fire-defeating scenario or fault:
          simulation-only, locked.
        </li>
        <li>
          <span className="mono">tier.grid-disturbance</span> — an electrical disturbance cannot come from a
          software injector: simulation-only, evidenced through commissioning.
        </li>
        <li>
          <span className="mono">tier.disaster</span> — beyond-system impact: simulation-only.
        </li>
        <li>
          <span className="mono">hard.ot-zone</span> — reaches an OT zone: GameDay at most, never software
          chaos.
        </li>
        <li>
          <span className="mono">tier.it-only</span> — IT-zone software faults only: software chaos.
        </li>
        <li>
          <span className="mono">confirm.controls-ee</span> — anything touching BESS, PCS or PLC is confirmed
          only by a controls/EE persona.
        </li>
      </ol>
      <h2>About the twin</h2>
      <p>
        A Go simulator of one fictional building: building load with seeded noise, a BESS with SoC and a
        lumped thermal model, a ramp-limited PCS with grid-forming ride-through, an EMS that reads SoC
        telemetry over a Modbus-like poll, and a dispatch gateway that sends setpoints and waits for acks.
        Setpoints, acks and telemetry travel over a real NATS server embedded in the process with no network
        listener, in lockstep with the virtual clock. The clock steps 1 ms around disturbances and 100 ms
        otherwise; a 4 h flexibility request simulates in well under a second. Seeded "recorded" traces come
        from a separate analytic generator, so the twin is never validated against its own output.
      </p>
      <h2>Personas</h2>
      <p>
        The persona picker is a role demonstration, not access control. Anyone holding the workspace link can
        act as any persona. The server still enforces each role's edit rights on every API and import call, so
        the rules are testable.
      </p>
      <h2>Labels</h2>
      <p className="small">
        [verified] read first-hand; [abstract verified] publisher or arXiv abstract only. Every company, site,
        utility, person and number in the data is fictional. Facts used come only from verified claims in the
        role research; everything else is a labelled parameter.
      </p>
    </article>
  );
}
