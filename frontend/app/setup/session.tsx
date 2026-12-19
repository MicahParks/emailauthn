import { useMutation } from "@connectrpc/connect-query";
import {
  createContext,
  useContext,
  useEffect,
  useMemo,
  useReducer,
  useState,
  type ReactNode,
} from "react";
import { flushSync } from "react-dom";
import { Navigate, useNavigate, useParams } from "react-router";
import { License, LicenseKeyState, Mode } from "~/gen/emailauthn/setup/v1/setup_pb";
import {
  SetupService,
  type BuildFilesResponse,
  type GetSetupResponse,
} from "~/gen/emailauthn/setup/v1/setup_service_pb";
import { toDate } from "~/api/time";
import { sentence } from "~/data/format";
import {
  draftOf,
  initialAnswers,
  issuesOf,
  loadedSteps,
  NAMES,
  reachable,
  resumeAt,
  stepsOf,
  unanswered,
  withVariable,
  type Answers,
  type Issue,
  type StepId,
} from "./model";
import { readSaved, restore, save, writeSaved } from "./persist";

type State = {
  answers: Answers;
  done: StepId[];
  issues: Issue[];
  forgotten: string[];
  downloaded: boolean;
};

type Action =
  | { type: "change"; change: Partial<Answers>; fields: string[] }
  | { type: "variable"; name: string; value: string }
  | { type: "issues"; issues: Issue[]; step?: StepId }
  | { type: "passed"; step: StepId }
  | { type: "downloaded" }
  | { type: "reset"; state: State };

export type Verified = {
  key: string;
  state: LicenseKeyState;
  problem: string;
  licensee: string;
  updateEnd: Date | undefined;
};

export type Built = { key: string; files: BuildFilesResponse | undefined };

type Session = State & {
  setup: GetSetupResponse;
  steps: StepId[];
  step: StepId;
  busy: boolean;
  failure: unknown;
  verified: Verified | undefined;
  built: Built | undefined;
  draftKey: string;
  saved: boolean;
  change: (change: Partial<Answers>, ...fields: string[]) => void;
  setVariable: (name: string, value: string) => void;
  setIssues: (issues: Issue[], step?: StepId) => void;
  setBuilt: (built: Built | undefined) => void;
  setFailure: (failure: unknown) => void;
  markDownloaded: () => void;
  verifying: boolean;
  verifyKey: () => void;
  advance: () => void;
  back: (() => void) | undefined;
  go: (step: StepId) => void;
  startOver: () => void;
};

const SessionContext = createContext<Session | undefined>(undefined);

export function useSetup(): Session {
  const session = useContext(SessionContext);
  if (!session) throw new Error("useSetup outside the setup session");
  return session;
}

export function useIssue(field: string): string | undefined {
  const { issues, step } = useSetup();
  const texts = issues
    .filter((issue) => issue.field === field && issue.step === step)
    .map((issue) => issue.text);
  return texts.length > 0 ? texts.join(" ") : undefined;
}

export function stepPath(step: StepId): string {
  return `/setup/${step}`;
}

function without<T>(list: T[], gone: (item: T) => boolean): T[] {
  return list.some(gone) ? list.filter((item) => !gone(item)) : list;
}

function reduce(state: State, action: Action): State {
  switch (action.type) {
    case "change":
      return {
        ...state,
        answers: { ...state.answers, ...action.change },
        issues: without(state.issues, (issue) => action.fields.includes(issue.field)),
        forgotten: without(state.forgotten, (name) => action.fields.includes(name)),
      };
    case "variable":
      return {
        ...state,
        answers: withVariable(state.answers, action.name, action.value),
        issues: without(state.issues, (issue) => issue.field === action.name),
        forgotten: without(state.forgotten, (name) => name === action.name),
      };
    case "issues":
      return {
        ...state,
        issues: action.step
          ? [...state.issues.filter((issue) => issue.step !== action.step), ...action.issues]
          : action.issues,
      };
    case "passed":
      return {
        ...state,
        done: state.done.includes(action.step) ? state.done : [...state.done, action.step],
        issues: without(state.issues, (issue) => issue.step === action.step),
      };
    case "downloaded":
      return state.downloaded ? state : { ...state, downloaded: true };
    case "reset":
      return action.state;
  }
}

function fresh(base: Answers): State {
  return { answers: base, done: loadedSteps(base), issues: [], forgotten: [], downloaded: false };
}

export function SetupSession({
  setup,
  children,
}: {
  setup: GetSetupResponse;
  children: ReactNode;
}) {
  const { settings, version, loadedFrom } = setup;
  const base = useMemo(() => initialAnswers(setup.draft), [setup.draft]);
  const [state, dispatch] = useReducer(reduce, undefined, (): State => {
    const saved = restore(readSaved(), base, settings, version, loadedFrom);
    return saved
      ? {
          answers: saved.answers,
          done: saved.done,
          issues: [],
          forgotten: saved.secrets,
          downloaded: saved.downloaded,
        }
      : fresh(base);
  });
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<unknown>(undefined);
  const [verified, setVerified] = useState<Verified | undefined>(undefined);
  const [built, setBuilt] = useState<Built | undefined>(undefined);
  const [savedKey, setSavedKey] = useState("");
  const navigate = useNavigate();
  const params = useParams();
  const validateDraft = useMutation(SetupService.method.validateDraft);
  const verifyLicenseKey = useMutation(SetupService.method.verifyLicenseKey);

  const { answers } = state;
  useEffect(() => {
    writeSaved(JSON.stringify(save(state, base, settings, version, loadedFrom)));
  }, [state, base, settings, version, loadedFrom]);

  const steps = stepsOf(answers);
  const draftKey = useMemo(() => JSON.stringify(draftOf(answers, settings)), [answers, settings]);
  const ready = built?.files !== undefined && built.key === draftKey;
  const done = ready ? state.done : without(state.done, (passed) => passed === "review");

  const wanted = params.step as StepId | undefined;
  const step = wanted && reachable(answers, done, wanted) ? wanted : resumeAt(answers, done);

  const go = (next: StepId) => {
    setFailure(undefined);
    void navigate(stepPath(next));
  };

  const fail = (issues: Issue[]) => {
    flushSync(() => dispatch({ type: "issues", issues, step }));
    document.querySelector<HTMLElement>("[data-invalid]")?.focus();
  };

  const verify = async (): Promise<Verified | undefined> => {
    const key = answers.licenseKey.trim();
    if (key === "") return undefined;
    if (verified?.key === key) return verified;
    const response = await verifyLicenseKey.mutateAsync({ licenseKey: key });
    const next: Verified = {
      key,
      state: response.state,
      problem: response.problem,
      licensee: response.license?.licensee ?? "",
      updateEnd: toDate(response.license?.updateEndTime),
    };
    setVerified(next);
    return next;
  };

  const keyIssues = async (): Promise<Issue[]> => {
    const report = await verify();
    if (!report || report.problem === "") return [];
    return [{ step: "license", field: NAMES.licenseKey, text: sentence(report.problem) }];
  };

  const check = async (): Promise<Issue[]> => {
    const empty = unanswered(step, answers);
    if (empty.length > 0) return empty;
    if (step === "license" && answers.license === License.COMMERCIAL) {
      const refused = await keyIssues();
      if (refused.length > 0) return refused;
    }
    if (answers.mode === Mode.UNSPECIFIED) return [];
    const response = await validateDraft.mutateAsync({ draft: draftOf(answers, settings) });
    return issuesOf(response.problems, answers, settings).filter((issue) => issue.step === step);
  };

  const advance = () => {
    const next = steps[steps.indexOf(step) + 1];
    if (busy || !next) return;
    if (step === "review") {
      if (!ready) return;
      dispatch({ type: "passed", step });
      go(next);
      return;
    }
    setBusy(true);
    setFailure(undefined);
    check()
      .then((issues) => {
        if (issues.length > 0) {
          fail(issues);
          return;
        }
        dispatch({ type: "passed", step });
        go(next);
      })
      .catch(setFailure)
      .finally(() => setBusy(false));
  };

  const previous = steps[steps.indexOf(step) - 1];
  const session: Session = {
    ...state,
    done,
    setup,
    steps,
    step,
    busy,
    failure,
    verified,
    built,
    draftKey,
    saved: ready && savedKey === draftKey,
    change: (change, ...fields) => dispatch({ type: "change", change, fields }),
    setVariable: (name, value) => dispatch({ type: "variable", name, value }),
    setIssues: (issues, only) => dispatch({ type: "issues", issues, step: only }),
    setBuilt,
    setFailure,
    markDownloaded: () => {
      setSavedKey(draftKey);
      dispatch({ type: "downloaded" });
    },
    verifying: verifyLicenseKey.isPending,
    verifyKey: () => {
      setFailure(undefined);
      keyIssues()
        .then((issues) => dispatch({ type: "issues", issues, step: "license" }))
        .catch(setFailure);
    },
    advance,
    back: previous ? () => go(previous) : undefined,
    go,
    startOver: () => {
      writeSaved(null);
      setBuilt(undefined);
      setSavedKey("");
      setVerified(undefined);
      setFailure(undefined);
      dispatch({ type: "reset", state: fresh(base) });
      void navigate(stepPath(resumeAt(base, loadedSteps(base))));
    },
  };

  if (wanted !== step) return <Navigate to={stepPath(step)} replace />;
  return <SessionContext.Provider value={session}>{children}</SessionContext.Provider>;
}
