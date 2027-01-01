// The way through a Work Role, for the page how-it-works/ and the front page. The list, the drawing (drawing.jsx) and the row of
// steps on the front page are all made from this, so they cannot differ. `text` stands on the page as it is here: plain words.

/** Who acts, with the icon the app has for them (lucide). */
export const people = { Owner: "Crown", Author: "PenLine", Learner: "User", Trainer: "UserCheck" }

/** The icon the app has for each of its sites. */
export const doors = { learn: "GraduationCap", teach: "School", org: "Building2", forge: "Hammer" }

/** The views of Readiness, in the order of the app. */
export const readiness = [
  { name: "Cards", line: "What is missing comes first", picture: "readiness", alt: "Readiness as cards: a ring says that 48 percent of 31 places are ready, and each qualification has a card with a block for each place, those that nobody fills yet first" },
  { name: "Board", line: "Each team beside each qualification", picture: "readiness-board", alt: "Readiness as a board: a row for each qualification and a column for each team, and below it who fills the places of the Red Team, with two that nobody fills yet" },
  { name: "Team map", line: "Where in the Organization it is", picture: "readiness-map", alt: "Readiness as a map: each team with a ring and its places, and a dashed red arrow to the two teams where nobody fills a place yet" },
]

export const steps = [
  {
    id: "teams", title: "Draw the teams", who: "Owner", site: "org", picture: "org-home",
    alt: "Home of Harbor Security Operations: an arrow leads to each team, and below the chart a table names the people of each team with their role and level",
    text: "An Admin makes the Organization and names its first Owner. The Owner adds the teams, as deep as they go, and adds people: by name who has an account, and by a link who is new. Everybody in the Organization sees who is where.",
  },
  {
    id: "role", title: "Say what a job asks", who: "Owner", site: "org", picture: "role",
    alt: "The Work Role Network Technician: its way from Training to Certified, its training of two Courses and a Simulation, its Skillbook and its two trainers",
    text: "A Work Role is a job people train for, with proficiency levels in your own words. Each level has its trainers, its training, and a Skillbook: what somebody shows before they work alone.",
  },
  {
    id: "training", title: "Build the training", who: "Author", site: "forge", picture: "range-design",
    alt: "A Range design in the Forge: the internet, the router and the VLANs on a map, and the YAML beside it",
    text: "An Author draws the lab on a map with its YAML beside it, and writes the Courses that use it. Or start with the ready-made ones: Linux, Windows, networks, SSH and Active Directory.",
  },
  {
    id: "ask", title: "Ask for the role", who: "Learner", site: "learn", picture: "ask",
    alt: "Qualifications in Learn: a request for SOC Analyst waits for an answer, and below it is a card for each other job of the Organization, to ask for",
    text: "Everybody sees every role of the Organization and can ask for it. One of its trainers or an Owner answers. An Owner can also give a role to people, many at once.",
  },
  {
    id: "learn", title: "Learn on real machines", who: "Learner", site: "learn", picture: "console",
    alt: "A Kali desktop in the browser, and beside it the instructions and the Checks of the lesson",
    text: "Everybody gets machines of their own, in the browser and beside the lesson. Guildhall looks at the machines and says what passed and what to try again.",
  },
  {
    id: "practice", title: "Practice with help", who: "Trainer", site: "teach", picture: "help", gets: "Qualified",
    alt: "The trainer's page of a live Simulation: the participant's screen, the button Stop helping and the machines of the Range",
    text: "In a Simulation, the trainer sees each participant's screen and can take control to help. The participant reads who does. Whoever finishes all of the training is Qualified, and works with supervision.",
  },
  {
    id: "sign", title: "Sign what they show", who: "Trainer", site: "org", picture: "skillbook",
    alt: "A trainer signs the Skillbook of Priya Nair: four line items are signed with a name and a date, and a fifth is chosen with a note",
    text: "The trainer signs each line item of the Skillbook that somebody showed them: at a desk, on a phone beside them, or on the Simulation that proved it. Each signature keeps the name, the day and a note.",
  },
  {
    id: "certify", title: "Certify", who: "Owner", site: "org", picture: "certify", gets: "Certified",
    alt: "An Owner is asked whether to certify Lena Fischer, above the six signatures of the Skillbook and the training that is done",
    text: "When everything is signed, the learner submits it. An Owner reads the signatures and certifies them, or sends it back with a reason. Whoever is Certified works alone, for good.",
  },
  {
    id: "ready", title: "See who is ready", who: "Owner", site: "org", picture: "readiness-map",
    alt: readiness[2].alt,
    text: "Say how many people a team needs. Readiness shows each place as ready, on the way or open, for each team and for the whole Organization: as cards, as a board or as a map.",
  },
]

/** Neighbors in a row that have the same one of `key`, as [value, first, last]. */
export function runs(from, to, key) {
  const out = []
  for (let i = from; i <= to; i++) {
    if (out.at(-1)?.[0] === steps[i][key]) out.at(-1)[2] = i
    else out.push([steps[i][key], i, i])
  }
  return out
}
