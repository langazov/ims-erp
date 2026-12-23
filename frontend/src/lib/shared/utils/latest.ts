/**
 * Keeps only the answer to the newest of several requests, so that a slow answer to an
 * older search cannot replace the results of a newer one. Older answers are never delivered.
 */
export function latest(): <T>(request: Promise<T>) => Promise<T> {
  let newest = 0;
  return <T>(request: Promise<T>) => {
    const id = ++newest;
    return new Promise<T>((resolve, reject) =>
      request.then(
        (value) => id === newest && resolve(value),
        (error) => id === newest && reject(error)
      )
    );
  };
}
