! c
program main
  implicit none
  integer :: i, n = 10
  real(8) :: x = 1.5
  do i = 1, n
    if (i == 2 .and. .true.) print *, 'it''s', sqrt(x)
  end do
end program main
