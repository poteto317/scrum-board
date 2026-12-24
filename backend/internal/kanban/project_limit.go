package kanban

// maxProjectsPerMember is how many projects someone who is not an admin may have created. Projects of
// others they are a member of do not count.
const maxProjectsPerMember = 3

const msgProjectLimit = "作れるプロジェクトは 3 件までです。"

// checkProjectLimit answers whether u, who has created that many projects, may create one more.
func checkProjectLimit(u User, created int) error {
	if u.Role != RoleAdmin && created >= maxProjectsPerMember {
		return ErrProjectLimit
	}
	return nil
}
