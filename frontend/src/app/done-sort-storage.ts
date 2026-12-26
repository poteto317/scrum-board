export const DONE_SORT_UPDATED_KEY = 'scrumboard:done-sort-updated';

function storageOrLocal(storage?: Storage): Storage {
  return storage ?? localStorage;
}

/** Whether Done is shown newest update first. Read failure or any value other than `"1"` → `false`. */
export function readDoneSortUpdated(storage?: Storage): boolean {
  try {
    return storageOrLocal(storage).getItem(DONE_SORT_UPDATED_KEY) === '1';
  } catch {
    return false;
  }
}

/** Does not throw: when the write fails, the choice lasts only as long as the page. */
export function writeDoneSortUpdated(on: boolean, storage?: Storage): void {
  try {
    storageOrLocal(storage).setItem(DONE_SORT_UPDATED_KEY, on ? '1' : '0');
  } catch {
    // Nothing to do: the board keeps the choice in memory.
  }
}
