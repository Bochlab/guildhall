# Example teams

An Owner adds these to an empty Organization with **Add examples**, and takes them out again with **Remove examples**. Nothing adds them by itself, and an upgrade changes none that is already there.

Each file is one team:

| Key | What it is |
| --- | --- |
| `name`, `description` | the team |
| `category` | what its qualifications are listed under |
| `qualifications` | its Work Roles and certifications, each with the keys below |
| `name`, `description` | the qualification. Two entries of one name are its levels |
| `kind` | `certification`, or nothing for a Work Role |
| `level` | which proficiency level of the Organization: 1 is the lowest. None for a certification |
| `builds_on` | for a certification, the `name` and `level` it usually stands on |
| `needs` | the readiness target of the team |
| `path` | its training: a `title` and the folders of ready-made Courses, in order. The Path is made when all of them are Public |
| `simulation` | a Scenario from a graded activity of a ready-made Course: its `course` and `unit`, a `name`, a `description` and the `minutes` |
| `skillbook` | an `intro`, then `sections` with a `title` and `items` |
