import { Fragment } from "react";

export function Breakable({ text }: { text: string }) {
  return text.split("_").map((part, index) => (
    <Fragment key={index}>
      {index > 0 && (
        <>
          _<wbr />
        </>
      )}
      {part}
    </Fragment>
  ));
}

const PART_END = /(?<=[\s_/.:=])(?=[^\s_/.:=])|(?<=[a-z0-9])(?=[A-Z])/;
const LONG_WORD = /(\S{20,})/;

export function BreakableWords({ text }: { text: string }) {
  return text.split(LONG_WORD).map((run, index) =>
    index % 2 === 0 ? (
      run
    ) : (
      <Fragment key={index}>
        {run.split(PART_END).map((part, at) => (
          <Fragment key={at}>
            {at > 0 && <wbr />}
            {part}
          </Fragment>
        ))}
      </Fragment>
    ),
  );
}

const MAX_LINE = 32;
const MAX_NARROW_LINE = 12;

export function BreakableName({ text }: { text: string }) {
  let line = 0;
  let narrowLine = 0;
  return text.split(PART_END).map((part, index) => {
    const wraps = line > 0 && line + part.length > MAX_LINE;
    const wrapsNarrow = wraps || (narrowLine > 0 && narrowLine + part.length > MAX_NARROW_LINE);
    const spaced = /\s$/.test(part);
    line = spaced ? 0 : wraps ? part.length : line + part.length;
    narrowLine = spaced ? 0 : wrapsNarrow ? part.length : narrowLine + part.length;
    return (
      <Fragment key={index}>
        {wrapsNarrow && <wbr className={wraps ? undefined : "docs-narrow-break"} />}
        {part}
      </Fragment>
    );
  });
}
