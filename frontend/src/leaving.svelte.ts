// What asks before the details of a machine close. A terminal in Live View ends with
// them, and so do the programs in it.
export const leaving = $state<{ ask?: (go: () => void) => void }>({})
export const depart = (go: () => void) => leaving.ask ? leaving.ask(go) : go()
