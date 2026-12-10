package users

import (
	"context"

	"logistics/internal/middleware"
	"logistics/internal/rbac"
	"logistics/internal/shared/basemodel"
	"logistics/internal/shared/codes"
	apperrors "logistics/internal/shared/errors"
)

func mutationActor(ctx context.Context, permission string) (middleware.AuthUser, bool, error) {
	actor, ok := middleware.AuthUserFromContext(ctx)
	if !ok {
		if basemodel.Actor(ctx) == basemodel.SystemUsername {
			return middleware.AuthUser{Role: rbac.RoleAdmin}, true, nil
		}
		return middleware.AuthUser{}, false, apperrors.ErrUnauthorized
	}
	if !codes.Validate(codes.USR, actor.Code) {
		return middleware.AuthUser{}, false, apperrors.ErrUnauthorized
	}
	if !rbac.Can(actor.Role, permission) {
		return middleware.AuthUser{}, false, apperrors.ErrForbidden
	}
	return actor, false, nil
}

func (s *Service) authorizeUserMutation(ctx context.Context, targetCode, permission string) (actor, target User, err error) {
	identity, system, err := mutationActor(ctx, permission)
	if err != nil {
		return User{}, User{}, err
	}
	actor, target, err = s.repo.lockMutationUsers(ctx, identity.Code, targetCode)
	if err != nil {
		return User{}, User{}, err
	}
	if system {
		actor.Role = rbac.RoleAdmin
	} else if actor.Code == "" || !actor.IsActive || !rbac.Can(actor.Role, permission) {
		return User{}, User{}, apperrors.ErrForbidden
	}
	if targetCode != "" && target.Code == "" {
		return User{}, User{}, apperrors.ErrNotFound
	}
	if target.Role == rbac.RoleAdmin && actor.Role != rbac.RoleAdmin {
		return User{}, User{}, apperrors.ErrForbidden
	}
	return actor, target, nil
}

func (s *Service) mutateUser(ctx context.Context, code string, changes UserChanges) (User, error) {
	var result User
	err := s.repo.inTx(ctx, func(ctx context.Context) error {
		actor, target, err := s.authorizeUserMutation(ctx, code, rbac.UsersUpdate)
		if err != nil {
			return err
		}
		changingRole := changes.Role != nil && *changes.Role != target.Role
		deactivating := changes.IsActive != nil && !*changes.IsActive
		if actor.Code == target.Code && (changingRole || deactivating) {
			return apperrors.ErrForbidden
		}
		if changingRole && !rbac.CanAssignRole(actor.Role, *changes.Role) {
			return apperrors.ErrForbidden
		}
		role, userType := target.Role, deref(target.UserType)
		if changes.UserType != nil {
			userType = *changes.UserType
		}
		if changingRole {
			role = *changes.Role
			if changes.UserType == nil {
				// A role change without an explicit type moves the type with it (driver -> FIELD_EXECUTIVE, ...).
				userType, _ = resolveUserType(nil, role)
				changes.UserType = &userType
			}
			if !canHaveCarrier(role, userType) && !changes.CarrierCode.Present {
				changes.CarrierCode = CarrierCodePatch{Present: true}
			}
		}
		if (changingRole || changes.UserType != nil) && !canHaveCarrier(role, userType) && !changes.CarrierCode.Present {
			changes.CarrierCode = CarrierCodePatch{Present: true}
		}
		if changes.CarrierCode.Present {
			if err := s.validateCarrier(ctx, role, userType, changes.CarrierCode.Value); err != nil {
				return err
			}
		}
		result, err = s.repo.Update(ctx, code, changes)
		return err
	})
	return result, mapRepositoryError("update user", err)
}

func deref(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
