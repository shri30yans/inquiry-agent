import { describeConnectionFailure } from "./connectionError";
import styles from "./ConnectionErrorMessage.module.css";

/** Announces why saving or verifying a connection failed, with a remedy when one is known. */
export function ConnectionErrorMessage({ message }: { message: string }) {
  const { remedy, detail } = describeConnectionFailure(message);
  return (
    <div className={styles.error} role="alert">
      <p>{remedy}</p>
      {detail ? <p className={styles.detail}>Server response: {detail}</p> : null}
    </div>
  );
}
